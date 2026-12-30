package cn.shengqiao.typewifi;

import java.io.File;
import java.awt.image.BufferedImage;
import javax.imageio.ImageIO;
import com.google.zxing.*;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;

public class ClientCheck {
    static void check(Link conn, String command, String text, String expect) throws Exception {
        String response=conn.request(command,text);
        if(!response.equals(expect))throw new AssertionError(command+" received "+response);
    }
    public static void main(String[] args) throws Exception {
        BufferedImage image=ImageIO.read(new File(args[0]));
        int w=image.getWidth(),h=image.getHeight();
        byte[] pixels=new byte[w*h];
        for(int y=0;y<h;y++)for(int x=0;x<w;x++)pixels[y*w+x]=(byte)(image.getRGB(x,y)&255);
        PlanarYUVLuminanceSource source=new PlanarYUVLuminanceSource(pixels,w,h,0,0,w,h,false);
        String qr=new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(source))).getText();
        int p=qr.indexOf('#')+1;
        String bad=qr.substring(0,p)+(qr.charAt(p)=='A'?'B':'A')+qr.substring(p+1);
        try(Link conn=new Link(bad)){
            try{conn.connect();throw new AssertionError("Bad pin accepted");}
            catch(javax.net.ssl.SSLException expected){}
        }
        try(Link conn=new Link(qr)){
            conn.connect();
            check(conn,"TEXT","语音输入","OK");
            check(conn,"TEXT","语音输好啦🙂\n第二行","OK");
            check(conn,"SEND","语音输好啦🙂\n第二行","OK");
            check(conn,"TEXT","无光标","WAIT");
            check(conn,"SEND","无光标","CLIP");
            check(conn,"PING",null,"OK");
        }
        System.out.println("ZXing -> Android Link -> pinned TLS -> Chinese/emoji revision -> send/clipboard OK");
    }
}
