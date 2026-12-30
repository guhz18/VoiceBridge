package cn.shengqiao.typewifi;

import android.app.Activity;
import android.content.Intent;
import android.graphics.*;
import android.hardware.Camera;
import android.os.Bundle;
import android.view.*;
import android.widget.*;
import com.google.zxing.*;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;
import java.util.concurrent.*;

@SuppressWarnings("deprecation")
public final class ScanActivity extends Activity implements TextureView.SurfaceTextureListener {
    private TextureView preview;
    private TextView hint;
    private Camera camera;
    private final ExecutorService worker=Executors.newSingleThreadExecutor();
    private boolean decoding,done;
    private int dp(int x){return Math.round(x*getResources().getDisplayMetrics().density);}
    public void onCreate(Bundle b){
        super.onCreate(b);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        FrameLayout root=new FrameLayout(this);
        root.setBackgroundColor(0xff102a30);
        preview=new TextureView(this);
        preview.setSurfaceTextureListener(this);
        root.addView(preview);
        root.addView(new View(this){
            protected void onDraw(Canvas c){
                float side=getWidth()*.74f,x=(getWidth()-side)/2,y=(getHeight()-side)/2;
                Paint p=new Paint(Paint.ANTI_ALIAS_FLAG);
                p.setColor(0x8c041d21);
                c.drawRect(0,0,getWidth(),y,p);c.drawRect(0,y+side,getWidth(),getHeight(),p);
                c.drawRect(0,y,x,y+side,p);c.drawRect(x+side,y,getWidth(),y+side,p);
                p.setColor(0xff79f3cf);p.setStrokeWidth(dp(4));p.setStrokeCap(Paint.Cap.ROUND);
                for(int i=0;i<4;i++){
                    c.drawLine(x,y,x+dp(30),y,p);c.drawLine(x,y,x,y+dp(30),p);
                    c.rotate(90,getWidth()/2f,getHeight()/2f);
                }
            }
        });
        hint=new TextView(this);
        hint.setTextColor(Color.WHITE);hint.setTextSize(16);hint.setGravity(Gravity.CENTER);
        hint.setText("将电脑上的声桥二维码放入框内");
        root.addView(hint,new FrameLayout.LayoutParams(-1,dp(130),Gravity.BOTTOM));
        TextView cancel=new TextView(this);
        cancel.setText("取消");cancel.setTextSize(17);cancel.setTextColor(Color.WHITE);cancel.setGravity(Gravity.CENTER);
        cancel.setOnClickListener(v->finish());
        root.addView(cancel,new FrameLayout.LayoutParams(dp(88),dp(70),Gravity.TOP|Gravity.START));
        setContentView(root);
    }

    private void open(){
        if(camera!=null||done||!preview.isAvailable())return;
        try{
            Camera.CameraInfo info=new Camera.CameraInfo();
            int id=0;
            for(int i=0;i<Camera.getNumberOfCameras();i++){
                Camera.getCameraInfo(i,info);
                if(info.facing==Camera.CameraInfo.CAMERA_FACING_BACK){id=i;break;}
            }
            Camera.getCameraInfo(id,info);
            camera=Camera.open(id);
            Camera.Parameters params=camera.getParameters();
            Camera.Size best=null;
            for(Camera.Size s:params.getSupportedPreviewSizes()){
                if(s.width<=1440 && (best==null || s.width*s.height>best.width*best.height))best=s;
            }
            if(best!=null)params.setPreviewSize(best.width,best.height);
            params.setPreviewFormat(ImageFormat.NV21);
            if(params.getSupportedFocusModes().contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE))
                params.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
            camera.setParameters(params);
            Camera.Size size=camera.getParameters().getPreviewSize();
            int rotation=getWindowManager().getDefaultDisplay().getRotation()*90;
            int angle=(info.orientation-rotation+360)%360;
            camera.setDisplayOrientation(angle);
            float aspect=angle%180==0?(float)size.width/size.height:(float)size.height/size.width;
            float ratio=aspect*preview.getHeight()/preview.getWidth();
            preview.setScaleX(Math.max(1,ratio));preview.setScaleY(Math.max(1,1/ratio));
            camera.setPreviewTexture(preview.getSurfaceTexture());
            camera.setPreviewCallback((bytes,cam)->{
                if(bytes==null||decoding||done||cam!=camera)return;
                decoding=true;
                worker.execute(()->decode(bytes,size.width,size.height,cam));
            });
            camera.startPreview();
        }catch(Exception e){release();hint.setText("相机不可用，请检查权限或关闭其他相机应用");}
    }
    private void decode(byte[] data,int w,int h,Camera source){
        String result=null;
        try{
            PlanarYUVLuminanceSource image=new PlanarYUVLuminanceSource(data,w,h,0,0,w,h,false);
            result=new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(image))).getText();
        }catch(Exception ignored){}
        final String code=result;
        runOnUiThread(()->{
            decoding=false;
            if(source!=camera||code==null||done)return;
            if(!Link.QR.matcher(code).matches()){hint.setText("请扫描声桥电脑端显示的二维码");return;}
            done=true;
            setResult(RESULT_OK,new Intent().putExtra("pair",code));finish();
        });
    }
    private void release(){if(camera!=null){camera.setPreviewCallback(null);camera.stopPreview();camera.release();camera=null;}}
    protected void onPause(){release();super.onPause();}
    protected void onResume(){super.onResume();open();}
    protected void onDestroy(){worker.shutdownNow();super.onDestroy();}
    public void onSurfaceTextureAvailable(SurfaceTexture s,int w,int h){open();}
    public boolean onSurfaceTextureDestroyed(SurfaceTexture s){release();return true;}
    public void onSurfaceTextureUpdated(SurfaceTexture s){}
    public void onSurfaceTextureSizeChanged(SurfaceTexture s,int w,int h){}
}
