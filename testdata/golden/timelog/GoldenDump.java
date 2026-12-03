import dke.data.common.timelog.Timelog;
import dke.data.common.timelog.TimelogColumn;
import dke.data.common.timelog.TimelogRecord;
import dke.data.isoxml.parser.IsoXmlTimelogReader;
import dke.data.isoxml.parser.isoxml.ISOXMLParser;
import dke.data.isoxml.parser.isoxml.IsoXmlElement;
import dke.data.isoxml.parser.isoxml.TimeLog;
import dke.data.isoxml.parser.isoxml.TimeLog.GpsTime;
import dke.data.isoxml.parser.isoxml.TimeLogEntry;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.util.*;
import java.util.stream.Stream;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;

/**
 * Writes the golden records of every TLG in a TASKDATA directory, as IO-Tool's
 * Java decoder (TimeLog/TimeLogEntry) and telemetry reader (IsoXmlTimelogReader)
 * produce them. Usage: GoldenDump <fixture dir> <fixture name>
 */
public class GoldenDump {
    static final ZoneId ZONE = ZoneId.of("Europe/Berlin");
    static final Map<String, String> FIELDS = Map.of(
            "positionNorth", "north", "positionEast", "east", "positionUp", "up",
            "positionStatus", "status", "pdop", "pdop", "hdop", "hdop",
            "numberOfSatellites", "satellites", "gpsUtcTime", "gpsUtcTime", "gpsUtcDate", "gpsUtcDate");

    public static void main(String[] args) throws Exception {
        byte[] zip = zip(Path.of(args[0]));
        ISOXMLParser parser = new ISOXMLParser(new ByteArrayInputStream(zip));
        IsoXmlElement taskdata = parser.readTaskData();
        parser.resolveAllXFR(taskdata, null);
        Map<String, Timelog> scaled = new HashMap<>();
        for (Timelog t : IsoXmlTimelogReader.readAll(new ByteArrayInputStream(zip), ZONE).getTimelogs())
            scaled.put(t.getName(), t);

        StringBuilder out = new StringBuilder();
        out.append("{\n\"fixture\": ").append(str(args[1])).append(",\n\"zone\": ").append(str(ZONE.getId()))
                .append(",\n\"timeLogs\": [");
        boolean firstTlg = true;
        for (IsoXmlElement tlg : parser.getAllTimeLogs()) {
            TimeLog tl = parser.getTimeLog(tlg);
            String name = tlg.getAttribute("filename").getStringValue();
            Timelog st = scaled.get(name);
            List<String> names = tl.getHeaderNames();
            int dlvs = tl.getDataLogValues().size();
            boolean[] logged = new boolean[dlvs];
            for (TimeLogEntry e : tl)
                for (int i = 0; i < dlvs; i++)
                    logged[i] |= e.hasValue(i);
            int[] col = new int[dlvs];
            int c = 0;
            for (int i = 0; i < dlvs; i++)
                col[i] = logged[i] ? c++ : -1;

            out.append(firstTlg ? "\n" : ",\n").append("{\"name\": ").append(str(name)).append(",\n\"columns\": [");
            firstTlg = false;
            boolean first = true;
            for (int i = 0; i < dlvs; i++) {
                if (col[i] < 0)
                    continue;
                TimelogColumn tc = st.getColumns().get(col[i]);
                out.append(first ? "\n" : ",\n").append("{\"dlv\": ").append(i).append(", \"ddi\": ").append(tc.getDdi())
                        .append(", \"designator\": ").append(str(tc.getDdiName()))
                        .append(", \"unit\": ").append(str(tc.getUnit()))
                        .append(", \"scale\": ").append(tc.getScale())
                        .append(", \"offset\": ").append(tc.getOffset())
                        .append(", \"decimals\": ").append(tc.getDecimals()).append("}");
                first = false;
            }
            out.append("],\n\"records\": [");
            for (int r = 0; r < tl.size(); r++) {
                TimeLogEntry e = tl.get(r);
                TimelogRecord sr = st.getRecords().get(r);
                out.append(r == 0 ? "\n" : ",\n").append("{");
                GpsTime t = e.getHead(0, GpsTime.class);
                if (t != null)
                    out.append("\"days\": ").append(t.days).append(", \"ms\": ").append(t.ms)
                            .append(", \"utc\": ").append(str(t.toInstant(ZoneOffset.UTC).toString()))
                            .append(", \"local\": ").append(str(sr.getTime().toString())).append(", ");
                out.append("\"issue\": ").append(str(e.hasError() ? e.getError() : "")).append(", \"position\": {");
                boolean firstField = true;
                for (int i = 1; i < names.size(); i++) {
                    Object v = e.getHead(i, Object.class);
                    if (v == null)
                        continue;
                    String n = FIELDS.get(names.get(i));
                    String text = v instanceof Byte ? Integer.toString(Byte.toUnsignedInt((Byte) v))
                            : n.equals("gpsUtcTime") && v instanceof Integer ? Long.toString(Integer.toUnsignedLong((Integer) v))
                            : v.toString();
                    out.append(firstField ? "" : ", ").append(str(n)).append(": ").append(text);
                    firstField = false;
                }
                out.append("}, \"values\": [");
                boolean firstValue = true;
                for (int i = 0; i < dlvs; i++) {
                    if (!e.hasValue(i))
                        continue;
                    out.append(firstValue ? "" : ", ").append("[").append(i).append(", ").append(e.getValue(i))
                            .append(", ").append(sr.getValue(col[i])).append("]");
                    firstValue = false;
                }
                out.append("]}");
            }
            out.append("]}");
        }
        out.append("]\n}\n");
        System.out.print(out);
    }

    static String str(String s) {
        StringBuilder b = new StringBuilder("\"");
        for (char ch : s.toCharArray()) {
            if (ch == '"' || ch == '\\')
                b.append('\\').append(ch);
            else if (ch < 0x20)
                b.append(String.format("\\u%04x", (int) ch));
            else
                b.append(ch);
        }
        return b.append('"').toString();
    }

    static byte[] zip(Path dir) throws Exception {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        try (ZipOutputStream zip = new ZipOutputStream(bytes); Stream<Path> files = Files.list(dir)) {
            for (Path f : (Iterable<Path>) files.sorted()::iterator) {
                zip.putNextEntry(new ZipEntry(f.getFileName().toString()));
                zip.write(Files.readAllBytes(f));
                zip.closeEntry();
            }
        }
        return bytes.toByteArray();
    }
}
