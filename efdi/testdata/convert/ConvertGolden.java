import com.google.protobuf.Timestamp;
import com.google.protobuf.util.Timestamps;
import com.mongodb.client.gridfs.model.GridFSFile;
import dke.data.backend.models.file.ExportFile;
import dke.data.backend.service.FileService;
import dke.data.efdi.parser.MainEfdiParser;
import dke.data.isoxml.parser.MainIsoXmlParser;
import org.bson.BsonObjectId;
import org.bson.Document;
import org.bson.types.ObjectId;
import org.springframework.data.mongodb.core.query.Query;
import org.springframework.data.mongodb.gridfs.GridFsOperations;
import org.springframework.data.mongodb.gridfs.GridFsResource;
import org.springframework.data.mongodb.gridfs.GridFsTemplate;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.PrintStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Date;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

/**
 * Runs IO-Tool's Java conversions and saves what they write, as goldens for
 * the efdi module's conversion tests.
 *
 * <pre>
 * ConvertGolden isoxml-to-efdi &lt;isoxml.zip&gt; &lt;out.zip&gt;   MainIsoXmlParser.efdi
 * ConvertGolden efdi-to-isoxml &lt;efdi.zip&gt; &lt;out.zip&gt;     MainEfdiParser.isoxml
 * ConvertGolden export isoxml|efdi &lt;in.zip&gt; &lt;timelog&gt; &lt;skip&gt; &lt;replaceTime&gt; &lt;out.zip&gt;
 *     FileService.getIsoXmlAsEfdi, the EFDI export with its parameters, on a
 *     stored ISOXML or EFDI time log file; "-" stands for an empty timelog
 *     or replaceTime.
 * </pre>
 *
 * Run it with -Duser.timezone set: Java reads time log times in the JVM's
 * default zone. The conversions print a stack trace and carry on when they
 * fail, so the harness fails when anything is printed to stderr but what
 * the conversions report on purpose and carry on from: MainIsoXmlParser's
 * warning that it ended a time log early, ISOXMLParser.resolveAllXFR's
 * message about an external file it cannot read, and an exception from
 * EFDItoISOXML.TLG, which makes MainEfdiParser leave out that time log's
 * files. That is passed on, and the output is written.
 */
public class ConvertGolden {

    public static void main(String[] args) throws Exception {
        PrintStream stderr = System.err;
        ByteArrayOutputStream errors = new ByteArrayOutputStream();
        System.setErr(new PrintStream(errors, true));
        byte[] out;
        try {
            out = run(args);
        } finally {
            System.setErr(stderr);
        }
        stderr.print(errors);
        String[] lines = errors.toString().split("\\R");
        for (int i = 0; i < lines.length; i++) {
            String line = lines[i];
            if (line.isEmpty() || line.startsWith("\tat ") || line.startsWith("WARNING: EFDI conversion of timelog ")
                    || line.matches("\\S+\\.xml: .*"))
                continue;
            boolean perTimeLog = false;
            for (int j = i + 1; j < lines.length && lines[j].startsWith("\tat "); j++)
                perTimeLog |= lines[j].startsWith("\tat dke.data.efdi.parser.EFDItoISOXML$TLG.");
            if (!perTimeLog)
                System.exit(1);
        }
        Files.write(Path.of(args[args.length - 1]), out);
    }

    private static byte[] run(String[] args) throws Exception {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        switch (args[0]) {
            case "isoxml-to-efdi":
                MainIsoXmlParser.efdi(new ByteArrayInputStream(Files.readAllBytes(Path.of(args[1]))), out);
                return out.toByteArray();
            case "efdi-to-isoxml":
                MainEfdiParser.isoxml(new ByteArrayInputStream(Files.readAllBytes(Path.of(args[1]))), out);
                return out.toByteArray();
            case "export":
                return export(args[1], Files.readAllBytes(Path.of(args[2])), args[3], Integer.parseInt(args[4]),
                        args[5]);
            default:
                throw new IllegalArgumentException(args[0]);
        }
    }

    /** Calls FileService.getIsoXmlAsEfdi on a file stored in a mocked GridFS. */
    private static byte[] export(String type, byte[] content, String timelog, int skip, String replaceTime)
            throws Exception {
        Document metadata = new Document("username", "golden").append("type",
                type.equals("efdi") ? FileService.TYPE_TIMELOG : FileService.TYPE_ISOXML);
        GridFSFile file = new GridFSFile(new BsonObjectId(new ObjectId()), "input.zip", content.length, 255 * 1024,
                new Date(0), metadata);
        GridFsTemplate template = mock(GridFsTemplate.class);
        when(template.findOne(any(Query.class))).thenReturn(file);
        GridFsOperations operations = mock(GridFsOperations.class);
        when(operations.getResource(file)).thenAnswer(i -> new GridFsResource(file, new ByteArrayInputStream(content)));
        FileService service = new FileService(null, template, operations, null, null, null);
        Timestamp rTime = replaceTime.equals("-") ? null : Timestamps.parse(replaceTime);
        try (ExportFile export = service.getIsoXmlAsEfdi("golden", new ObjectId(), timelog.equals("-") ? "" : timelog,
                skip, rTime)) {
            return Files.readAllBytes(export.path());
        }
    }
}
