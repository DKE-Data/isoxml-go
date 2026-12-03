import dke.data.isoxml.parser.MainIsoXmlParser;
import dke.data.common.parser.ParserAPI.Validation;
import java.io.*;
public class RunValidate {
  public static void main(String[] a) throws Exception {
    try (InputStream in = new FileInputStream(a[0])) {
      Validation v = MainIsoXmlParser.validate(in);
      for (String s : v) System.out.println(s);
    }
  }
}
