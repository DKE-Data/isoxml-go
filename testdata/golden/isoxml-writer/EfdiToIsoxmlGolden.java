import com.google.protobuf.ByteString;
import com.google.protobuf.Timestamp;
import dke.data.common.proto.GrpcEfdi;
import dke.data.efdi.parser.MainEfdiParser;
import dke.data.isoxml.parser.MainIsoXmlParser;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.zip.ZipEntry;
import java.util.zip.ZipOutputStream;

/**
 * Runs IO-Tool's Java EFDI to ISOXML conversion (MainEfdiParser.isoxml, which writes with
 * IsoxmlCreator and TimeLog) and saves the ISOXML zip it writes.
 *
 * <pre>
 * EfdiToIsoxmlGolden synthetic &lt;efdi-out.zip&gt; &lt;isoxml-out.zip&gt;  the invented EFDI set below
 * EfdiToIsoxmlGolden efdi &lt;efdi.zip&gt; &lt;isoxml-out.zip&gt;             an EFDI zip
 * EfdiToIsoxmlGolden isoxml &lt;isoxml.zip&gt; &lt;isoxml-out.zip&gt;         an ISOXML zip, through Java's
 *                                                                  ISOXML to EFDI conversion first
 * </pre>
 */
public class EfdiToIsoxmlGolden {

    public static void main(String[] args) throws IOException {
        byte[] efdi;
        switch (args[0]) {
            case "synthetic":
                efdi = syntheticEfdi();
                Files.write(Path.of(args[1]), efdi);
                break;
            case "efdi":
                efdi = Files.readAllBytes(Path.of(args[1]));
                break;
            case "isoxml":
                ByteArrayOutputStream converted = new ByteArrayOutputStream();
                MainIsoXmlParser.efdi(new ByteArrayInputStream(Files.readAllBytes(Path.of(args[1]))), converted);
                efdi = converted.toByteArray();
                break;
            default:
                throw new IllegalArgumentException(args[0]);
        }
        try (OutputStream out = Files.newOutputStream(Path.of(args[2]))) {
            MainEfdiParser.isoxml(new ByteArrayInputStream(efdi), out);
        }
    }

    private static GrpcEfdi.UID uid(long n) {
        return GrpcEfdi.UID.newBuilder().setNumber(n).build();
    }

    private static ByteString hex(String s) {
        byte[] b = new byte[s.length() / 2];
        for (int i = 0; i < b.length; i++)
            b[i] = (byte) Integer.parseInt(s.substring(2 * i, 2 * i + 2), 16);
        return ByteString.copyFrom(b);
    }

    private static GrpcEfdi.DeviceElement.Builder det(long id, int oid, GrpcEfdi.DeviceElement.DeviceElementType type,
            String designator, int number, int parent, int... refs) {
        GrpcEfdi.DeviceElement.Builder b = GrpcEfdi.DeviceElement.newBuilder().setDeviceElementId(uid(id))
                .setDeviceElementObjectId(oid).setDeviceElementType(type).setDeviceElementDesignator(designator)
                .setDeviceElementNumber(number).setParentObjectId(parent);
        for (int ref : refs)
            b.addDeviceObjectReference(GrpcEfdi.DeviceObjectReference.newBuilder().setDeviceObjectId(ref));
        return b;
    }

    private static GrpcEfdi.DeviceProcessData dpd(int oid, int ddi, int property, int triggers, String designator, int dvp) {
        return GrpcEfdi.DeviceProcessData.newBuilder().setDeviceProcessDataObjectId(oid).setDeviceProcessDataDdi(ddi)
                .setDeviceProcessDataProperty(property).setDeviceProcessDataTriggerMethods(triggers)
                .setDeviceProcessDataDesignator(designator).setDeviceValuePresentationObjectId(dvp).build();
    }

    private static GrpcEfdi.DeviceValuePresentation dvp(int oid, long offset, double scale, int decimals, String unit) {
        return GrpcEfdi.DeviceValuePresentation.newBuilder().setDeviceValuePresentationObjectId(oid).setOffset(offset)
                .setScale(scale).setNumberOfDecimals(decimals).setUnitDesignator(unit).build();
    }

    private static GrpcEfdi.DataLogValue dlv(long det, int ddi, long value) {
        return GrpcEfdi.DataLogValue.newBuilder().setDeviceElementIdRef(uid(det)).setProcessDataDdi(ddi)
                .setProcessDataValue(value).build();
    }

    private static GrpcEfdi.Time time(String at, double north, double east, long up,
            GrpcEfdi.Position.PositionStatus status, GrpcEfdi.DataLogValue... values) {
        Instant i = Instant.parse(at);
        GrpcEfdi.Time.Builder b = GrpcEfdi.Time.newBuilder()
                .setStart(Timestamp.newBuilder().setSeconds(i.getEpochSecond()).setNanos(i.getNano()))
                .setType(GrpcEfdi.Time.TimeType.D_EFFECTIVE)
                .setPositionStart(GrpcEfdi.Position.newBuilder().setPositionNorth(north).setPositionEast(east)
                        .setPositionUp(up).setPositionStatus(status));
        for (GrpcEfdi.DataLogValue v : values)
            b.addDataLogValue(v);
        return b.build();
    }

    /** An invented sprayer and tractor with two time logs. Every name and number is made up. */
    static byte[] syntheticEfdi() throws IOException {
        GrpcEfdi.DeviceElement.DeviceElementType device = GrpcEfdi.DeviceElement.DeviceElementType.C_DEVICE;
        GrpcEfdi.DeviceElement.DeviceElementType function = GrpcEfdi.DeviceElement.DeviceElementType.C_FUNCTION;
        GrpcEfdi.DeviceElement.DeviceElementType section = GrpcEfdi.DeviceElement.DeviceElementType.C_SECTION;
        GrpcEfdi.Device sprayer = GrpcEfdi.Device.newBuilder().setDeviceId(uid(1)).setDeviceDesignator("Test sprayer")
                .setDeviceSoftwareVersion("1.2.3").setDeviceSerialNumber("SN-0001")
                .setClientName(hex("A00086000DF95589")).setDeviceStructureLabel(hex("31303030303030"))
                .setDeviceLocalizationLabel(hex("FF000000406564"))
                .addDeviceValuePresentation(dvp(10, 0, 0.01, 2, "l/ha"))
                .addDeviceValuePresentation(dvp(11, -100, 1, 0, "mm"))
                .addDeviceValuePresentation(dvp(12, 0, 0.1f, 1, "u1"))
                .addDeviceProcessData(dpd(20, 0x0001, 1, 8, "Rate", 10))
                .addDeviceProcessData(dpd(21, 0x0043, 0, 1, "Width", 11))
                .addDeviceProcessData(dpd(22, 0x00A1, 0, 8, "Section state", 0))
                .addDeviceProcessData(dpd(23, 0xE001, 0, 16, "", 12))
                .addDeviceProperty(GrpcEfdi.DeviceProperty.newBuilder().setDevicePropertyObjectId(30)
                        .setDevicePropertyDdi(0x0086).setDevicePropertyValue(1500).setDevicePropertyDesignator("Offset x")
                        .setDeviceValuePresentationObjectId(11))
                .addDeviceProperty(GrpcEfdi.DeviceProperty.newBuilder().setDevicePropertyObjectId(31)
                        .setDevicePropertyDdi(0x0087).setDevicePropertyValue(-250))
                .addDeviceElement(det(101, 1, device, "Sprayer", 0, 0, 30, 31, 23))
                .addDeviceElement(det(102, 2, function, "Boom", 1, 1, 20, 21))
                .addDeviceElement(det(103, 3, section, "Section 1", 2, 2, 22))
                .addDeviceElement(det(104, 4, section, "Section 2", 3, 2, 22))
                .build();
        GrpcEfdi.Device tractor = GrpcEfdi.Device.newBuilder().setDeviceId(uid(2)).setDeviceDesignator("Test tractor")
                .setClientName(hex("A00084000DF95500")).setDeviceStructureLabel(hex("32303030303030"))
                .setDeviceLocalizationLabel(hex("FF000000406564"))
                .addDeviceValuePresentation(dvp(1, 0, 0.001, 3, "km/h"))
                .addDeviceProcessData(dpd(2, 0x0397, 0, 1, "Speed", 1))
                .addDeviceElement(det(201, 3, device, "Tractor", 0, 0, 2))
                .build();
        GrpcEfdi.ISO11783_TaskData dd = GrpcEfdi.ISO11783_TaskData.newBuilder()
                .setVersionMajor(GrpcEfdi.ISO11783_TaskData.VersionMajor.VERSION_MAJOR_E2_FDIS).setVersionMinor(3)
                .setManagementSoftwareManufacturer("isoxml-go test data").setManagementSoftwareVersion("1.0")
                .setTaskControllerManufacturer("isoxml-go test data").setTaskControllerVersion("2.0")
                .setDataTransferOrigin(GrpcEfdi.ISO11783_TaskData.DataTransferOrigin.DATA_TRANSFER_ORIGIN_MICS)
                .setDataTransferLanguage("en").addDevice(sprayer).addDevice(tractor).build();

        GrpcEfdi.Position.PositionStatus rtk = GrpcEfdi.Position.PositionStatus.D_RTK_FINTEGER;
        GrpcEfdi.Position.PositionStatus dgnss = GrpcEfdi.Position.PositionStatus.D_DGNSS;
        GrpcEfdi.TimeLog first = GrpcEfdi.TimeLog.newBuilder().setFilename("TLG00001")
                .addTime(time("2026-06-01T06:30:00Z", 52.123456789, 8.987654321, 0, rtk,
                        dlv(102, 0x0001, 15000), dlv(102, 0x0043, 24000), dlv(201, 0x0397, 8500)))
                .addTime(time("2026-06-01T06:30:01.250Z", 52.1234571, 8.9876549, 0, rtk,
                        dlv(103, 0x00A1, 1), dlv(104, 0x00A1, 0), dlv(102, 0x0001, -42)))
                .addTime(time("2026-06-01T06:30:02.500Z", -0.00000001, -0.00000019, 0, rtk))
                .addTime(time("2026-06-01T06:30:03Z", 52.12346, 8.98766, 0, rtk,
                        dlv(201, 0x0397, 2147483647L), dlv(101, 0xE001, -2147483648L)))
                .addTime(time("2026-06-01T23:59:59.999Z", 52.12347, 8.98767, 0,
                        GrpcEfdi.Position.PositionStatus.D_SIMULATE_MODE, dlv(102, 0x0001, 0)))
                .build();
        GrpcEfdi.TimeLog second = GrpcEfdi.TimeLog.newBuilder().setFilename("TLG00002")
                .addTime(time("2026-06-02T10:00:00Z", -33.9249, 18.4241, 85, dgnss, dlv(102, 0x0043, 12000)))
                .addTime(time("2026-06-02T10:00:00.200Z", -33.92491, 18.42412, -3, dgnss,
                        dlv(102, 0x0043, 12000), dlv(103, 0x00A1, 1)))
                .addTime(time("2026-06-02T10:00:00.400Z", -33.92492, 18.42414, 0, dgnss))
                .build();

        ByteArrayOutputStream out = new ByteArrayOutputStream();
        try (ZipOutputStream zip = new ZipOutputStream(out)) {
            zip.putNextEntry(new ZipEntry("DeviceDescription.bin"));
            dd.writeTo(zip);
            zip.closeEntry();
            for (GrpcEfdi.TimeLog tl : new GrpcEfdi.TimeLog[] { first, second }) {
                zip.putNextEntry(new ZipEntry(tl.getFilename() + ".bin"));
                tl.writeTo(zip);
                zip.closeEntry();
            }
        }
        return out.toByteArray();
    }
}
