import com.google.protobuf.Message;
import com.google.protobuf.util.JsonFormat;
import efdi.Efdi;

import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;

/**
 * Prints an EFDI Timelog zip entry as JSON with the printer IO-Tool's Java
 * backend uses. See testdata/README.md.
 *
 * <p>Usage: {@code java DumpJson <entry.bin> <out.json>}. DeviceDescription.bin
 * is read as ISO11783_TaskData, every other entry as TimeLog.
 */
public final class DumpJson {
    private DumpJson() {
    }

    public static void main(String[] args) throws Exception {
        Path in = Path.of(args[0]);
        byte[] data = Files.readAllBytes(in);
        Message message = in.getFileName().toString().equals("DeviceDescription.bin")
                ? Efdi.ISO11783_TaskData.parseFrom(data)
                : Efdi.TimeLog.parseFrom(data);
        String json = JsonFormat.printer().includingDefaultValueFields().print(message);
        Files.write(Path.of(args[1]), (json + "\n").getBytes(StandardCharsets.UTF_8));
    }
}
