import dke.data.common.parser.ParserAPI.Validation;
import dke.data.isoxml.parser.isoxml.ISOXMLParser;
import dke.data.isoxml.parser.isoxml.IsoXmlElement;
import java.io.*;

/** Applies IsoXmlElement.getErrors to every element of TASKDATA.XML (after XFR merge) and of LINKLIST.XML. */
public class RunValidateDeep {
  static void walk(IsoXmlElement e, Validation out) {
    out.addAll(e.getErrors());
    for (IsoXmlElement c : e.getChildren()) walk(c, out);
  }
  public static void main(String[] a) throws Exception {
    Validation v = new Validation();
    try (InputStream in = new FileInputStream(a[0])) {
      ISOXMLParser p = new ISOXMLParser(in);
      IsoXmlElement td = p.readTaskData();
      p.resolveAllXFR(td, v);
      walk(td, v);
      for (IsoXmlElement afe : td.findChildren("AFE")) {
        try { walk(p.getLinkList(afe), v); } catch (IllegalArgumentException e) { }
      }
    } catch (Exception e) { v.fatal(String.valueOf(e.getMessage())); }
    for (String s : v) System.out.println(s);
  }
}
