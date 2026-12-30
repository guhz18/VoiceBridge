package cn.shengqiao.typewifi;

import android.Manifest;
import android.app.*;
import android.content.*;
import android.content.ClipboardManager;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.database.sqlite.SQLiteDatabase;
import android.graphics.*;
import android.graphics.drawable.GradientDrawable;
import android.os.*;
import android.text.*;
import android.view.*;
import android.view.inputmethod.*;
import android.widget.*;
import java.text.SimpleDateFormat;
import java.util.*;
import java.util.concurrent.*;

public final class MainActivity extends Activity {
    static final int INK=0xff142e35, SUB=0xff526b73, ACCENT=0xff007869, PALE=0xffdef4ee,
        LIGHT=0xffe5eeed, PAPER=0xfff3f6f6, WHITE=0xffffffff, WARN=0xff995518;
    final Handler handler=new Handler(Looper.getMainLooper());
    final ExecutorService io=Executors.newSingleThreadExecutor();
    private SQLiteDatabase db;
    private LinearLayout root;
    private EditText editor;
    private TextView state,number,send,fresh,connect;
    private Link link;
    private boolean visible,ready,busy,sending,reset,paused,dirty,programmatic,waiting,historyOpen;
    private long nextEdit,nextPing;
    private String draft="",record=UUID.randomUUID().toString();
    private int dp(int x){return Math.round(x*getResources().getDisplayMetrics().density);}
    private long now(){return SystemClock.uptimeMillis();}
    private void toast(String s){Toast.makeText(this,s,Toast.LENGTH_SHORT).show();}
    private GradientDrawable bg(int c,int radius){
        GradientDrawable g=new GradientDrawable();g.setCornerRadius(dp(radius));g.setColor(c);return g;
    }
    private LinearLayout stack(int direction){
        LinearLayout l=new LinearLayout(this);l.setOrientation(direction);l.setGravity(Gravity.CENTER_VERTICAL);return l;
    }
    private LinearLayout.LayoutParams lp(int w,int h,float weight){
        return new LinearLayout.LayoutParams(w<=0?w:dp(w),h<=0?h:dp(h),weight);
    }
    private TextView text(String s,int size,int color,boolean bold){
        TextView v=new TextView(this);v.setText(s);v.setTextSize(size);v.setTextColor(color);
        v.setGravity(Gravity.CENTER_VERTICAL);
        if(bold)v.setTypeface(Typeface.DEFAULT_BOLD);
        return v;
    }
    private TextView button(String s,boolean primary,View.OnClickListener action){
        TextView v=text(s,16,primary?WHITE:ACCENT,true);
        v.setGravity(Gravity.CENTER);v.setBackground(bg(primary?ACCENT:LIGHT,14));
        v.setOnClickListener(action);v.setPadding(dp(12),0,dp(12),0);
        return v;
    }
    private void gap(LinearLayout l,int n){l.addView(new Space(this),lp(n,n,0));}
    private void header(){
        root=stack(LinearLayout.VERTICAL);root.setPadding(dp(20),dp(12),dp(20),dp(14));
        LinearLayout top=stack(LinearLayout.HORIZONTAL);
        ImageView logo=new ImageView(this);logo.setImageResource(R.drawable.icon);
        top.addView(logo,lp(36,36,0));gap(top,10);
        top.addView(text("声桥",22,INK,true),lp(0,-2,1));
        TextView history=text("历史记录",15,ACCENT,true);history.setGravity(Gravity.CENTER);
        history.setOnClickListener(v->showHistory());
        top.addView(history,lp(80,46,0));
        root.addView(top,lp(-1,48,0));
        setContentView(root);
    }

    public void onCreate(Bundle state){
        super.onCreate(state);
        db=openOrCreateDatabase("history.db",MODE_PRIVATE,null);
        db.execSQL("CREATE TABLE IF NOT EXISTS sent (id TEXT PRIMARY KEY, stamp INTEGER, body TEXT, route TEXT)");
        if(state!=null)draft=state.getString("draft","");
        landing("");
        handler.post(pump);
    }
    protected void onSaveInstanceState(Bundle b){super.onSaveInstanceState(b);b.putString("draft",draft);}
    protected void onResume(){super.onResume();visible=true;}
    protected void onPause(){visible=false;super.onPause();}
    protected void onDestroy(){
        handler.removeCallbacksAndMessages(null);
        if(link!=null)link.close();
        link=null;io.shutdownNow();db.close();super.onDestroy();
    }

    private void landing(String message){
        header();
        getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        LinearLayout body=stack(LinearLayout.VERTICAL);body.setGravity(Gravity.CENTER);
        ImageView img=new ImageView(this);img.setImageResource(R.drawable.icon);
        body.addView(img,lp(84,84,0));gap(body,25);
        TextView title=text("用手机，给电脑输入",25,INK,true);title.setGravity(Gravity.CENTER);
        body.addView(title,lp(-1,-2,0));gap(body,14);
        TextView desc=text("两台设备连接同一 Wi-Fi\n打开电脑上的声桥，扫描窗口中的二维码",15,SUB,false);
        desc.setGravity(Gravity.CENTER);desc.setLineSpacing(dp(5),1);body.addView(desc,lp(-1,-2,0));
        gap(body,30);
        state=text(message,14,WARN,false);state.setGravity(Gravity.CENTER);
        body.addView(state,lp(-1,-2,0));
        if(!draft.isEmpty()){
            gap(body,12);TextView kept=text("上次输入仍保留  ·  点击复制",14,ACCENT,true);
            kept.setOnClickListener(v->copyPhone(draft));body.addView(kept);
        }
        root.addView(body,lp(-1,0,1));
        connect=button("扫码连接电脑",true,v->scan());root.addView(connect,lp(-1,56,0));
        TextView foot=text("仅传输文字  ·  双端本地保存历史",13,SUB,false);
        foot.setGravity(Gravity.CENTER);root.addView(foot,lp(-1,46,0));
    }

    private void scan(){
        if(checkSelfPermission(Manifest.permission.CAMERA)!=PackageManager.PERMISSION_GRANTED)
            requestPermissions(new String[]{Manifest.permission.CAMERA},10);
        else startActivityForResult(new Intent(this,ScanActivity.class),11);
    }
    public void onRequestPermissionsResult(int req,String[] perms,int[] results){
        super.onRequestPermissionsResult(req,perms,results);
        if(req==10 && results.length>0 && results[0]==PackageManager.PERMISSION_GRANTED)scan();
        else state.setText("扫码需要相机权限，请在系统设置中允许使用相机");
    }
    protected void onActivityResult(int req,int code,Intent data){
        super.onActivityResult(req,code,data);
        if(req!=11||code!=RESULT_OK||data==null)return;
        try{link=new Link(data.getStringExtra("pair"));}
        catch(Exception e){state.setText("二维码无效，请重新扫描");return;}
        Link conn=link;
        connect.setEnabled(false);connect.setText("正在连接…");state.setText("");
        io.execute(()->{
            try{
                conn.connect();
                handler.post(()->{
                    if(link!=conn)return;
                    ready=true;nextPing=now()+1700;record=UUID.randomUUID().toString();compose();
                });
            }catch(Exception e){handler.post(()->{if(link==conn)disconnect("连接失败，请确认同一网络并刷新电脑二维码");});}
        });
    }
    private void disconnect(String why){
        if(link!=null)link.close();
        link=null;ready=busy=sending=reset=paused=dirty=waiting=false;
        if(editor!=null)((InputMethodManager)getSystemService(INPUT_METHOD_SERVICE)).hideSoftInputFromWindow(editor.getWindowToken(),0);
        editor=null;landing(why);
    }

    private void compose(){
        header();
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        LinearLayout row=stack(LinearLayout.HORIZONTAL);
        row.addView(text("●  已连接   "+link.host,14,ACCENT,true),lp(0,-1,1));
        TextView end=text("断开",14,SUB,false);end.setGravity(Gravity.CENTER);
        end.setOnClickListener(v->{if(!sending)disconnect("连接已断开");});
        row.addView(end,lp(58,-1,0));root.addView(row,lp(-1,44,0));
        LinearLayout card=stack(LinearLayout.VERTICAL);
        card.setBackground(bg(WHITE,18));card.setPadding(dp(16),dp(8),dp(16),dp(12));
        editor=new EditText(this);editor.setBackground(null);editor.setTextColor(INK);editor.setTextSize(19);
        editor.setGravity(Gravity.TOP|Gravity.START);editor.setHintTextColor(0xff85989c);
        editor.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_FLAG_MULTI_LINE|InputType.TYPE_TEXT_FLAG_CAP_SENTENCES);
        editor.setImeOptions(EditorInfo.IME_FLAG_NO_EXTRACT_UI);
        editor.setHint("用手机输入法听写或打字…");
        editor.setFilters(new InputFilter[]{new InputFilter.LengthFilter(2000)});
        editor.setText(draft);editor.setSelection(draft.length());
        card.addView(editor,lp(-1,0,1));
        number=text("",13,SUB,false);number.setGravity(Gravity.END|Gravity.CENTER_VERTICAL);
        card.addView(number,lp(-1,24,0));
        root.addView(card,lp(-1,0,1));
        state=text("",14,SUB,false);state.setMaxLines(2);
        root.addView(state,lp(-1,64,0));
        LinearLayout actions=stack(LinearLayout.HORIZONTAL);
        fresh=button("新片段",false,v->newSegment());
        send=button("发送",true,v->{if(!sending && !draft.isEmpty()){sending=true;buttons();status("正在发送…",SUB);}});
        actions.addView(fresh,lp(0,52,1));gap(actions,12);actions.addView(send,lp(0,52,1.5f));
        root.addView(actions,lp(-1,-2,0));
        buttons();
        status(draft.isEmpty()?"电脑有输入光标时，文字会自动同步":"保留了上次文字，编辑或点发送可继续",SUB);
        editor.addTextChangedListener(new TextWatcher(){
            public void beforeTextChanged(CharSequence s,int a,int b,int c){}
            public void onTextChanged(CharSequence s,int a,int b,int c){}
            public void afterTextChanged(Editable s){
                if(programmatic)return;
                draft=s.toString();
                if(!dirty || waiting) nextEdit=now()+110;
                dirty=true;waiting=false;
                if(!paused)status("正在同步…",SUB);
                buttons();
            }
        });
        editor.requestFocus();
        editor.postDelayed(()->{if(ready && editor!=null)((InputMethodManager)getSystemService(INPUT_METHOD_SERVICE)).showSoftInput(editor,0);},200);
    }
    private void status(String msg,int c){state.setText(msg);state.setTextColor(c);}
    private void buttons(){
        boolean canSend=!paused && !sending && !draft.isEmpty();
        send.setEnabled(canSend);send.setAlpha(canSend?1:.48f);
        fresh.setEnabled(!sending&&!draft.isEmpty());fresh.setAlpha(fresh.isEnabled()?1:.5f);
        editor.setEnabled(!sending);
        number.setText(draft.length()+" / 2000");
    }
    private void clearDraft(){
        draft="";record=UUID.randomUUID().toString();
        dirty=waiting=sending=false;
        programmatic=true;
        editor.setText("");programmatic=false;
        buttons();editor.requestFocus();
    }
    private void newSegment(){
        if(dirty||busy && !waiting){
            new AlertDialog.Builder(this).setTitle("新建片段？")
                .setMessage("保留电脑上已有的文字，清空手机输入框。未同步的修改会丢失。")
                .setPositiveButton("新建",(d,i)->beginNew()).setNegativeButton("取消",null).show();
        }else beginNew();
    }
    private void beginNew(){if(!ready||sending)return;reset=true;clearDraft();status("已新建片段，可切换电脑输入位置",ACCENT);}

    // Only one command can be in flight. While awaiting the reply, coalesce
    // input method revisions into the latest snapshot instead of queuing keys.
    private final Runnable pump=new Runnable(){
        public void run(){
            handler.postDelayed(this,50);
            if(!ready||busy)return;
            if(reset){reset=false;request("NEW",null);}
            else if(sending)request("SEND",draft);
            else if(visible && !historyOpen && dirty && !paused && now()>=nextEdit){
                dirty=false;request("TEXT",draft);
            }else if(now()>=nextPing)request("PING",null);
        }
    };
    private void request(String cmd,String body){
        busy=true;
        Link conn=link;
        String id=record;
        String wire=body==null?null:body.replace("\r\n","\n").replace('\r','\n').replace('\t',' ');
        io.execute(()->{
            try{
                String result=conn.request(cmd,wire);
                handler.post(()->{
                    if(conn!=link)return;
                    busy=false;nextPing=now()+1600;
                    if(wire!=null && ("OK".equals(result)||"CLIP".equals(result)))archive(id,wire,result);
                    if(!id.equals(record))return;
                    handle(cmd,body,result);
                });
            }catch(Exception e){
                handler.post(()->{if(conn==link)disconnect("连接已断开，请核对电脑文字后重新扫码");});
            }
        });
    }
    private void handle(String cmd,String body,String r){
        boolean manual=cmd.equals("SEND");
        if(manual)sending=false;
        if("PAUSED".equals(r)){
            paused=true;
            if("TEXT".equals(cmd))dirty=true;
            status("电脑已暂停，恢复后继续同步",WARN);buttons();return;
        }
        if("PING".equals(cmd)){
            if(paused){paused=false;status("已恢复同步",ACCENT);buttons();}
            return;
        }
        if("NEW".equals(cmd))return;
        if(!manual && (sending||!draft.equals(body)))return;
        waiting=false;
        switch(r){
            case "OK":case "CLIP":
                if(manual)clearDraft();
                status("CLIP".equals(r)?"已复制到电脑剪贴板，可直接粘贴":manual?"已发送并归档":"已同步到电脑  ·  换位置前点「新片段」",ACCENT);
                break;
            case "WAIT":
                waiting=dirty=true;nextEdit=now()+800;
                status("等待电脑输入光标。点发送仍无法输入时，将复制到电脑剪贴板。",WARN);break;
            case "MOVED":case "RESET":
                dirty=true;nextEdit=Long.MAX_VALUE;waiting=true;
                status("输入位置已改变。请核对电脑文字，点发送可复制整段。",WARN);break;
            case "HISTORY":status("电脑历史记录写入失败，请检查目录权限后重试",WARN);break;
            case "COPY_FAILED":status("电脑剪贴板写入失败，文字已保留，请重试",WARN);break;
            default:status("文字含不支持的控制字符，请修改后重试",WARN);
        }
        buttons();
    }

    private void archive(String id,String body,String route){
        try{
            if(body.isEmpty()){db.delete("sent","id=?",new String[]{id});return;}
            ContentValues v=new ContentValues();
            v.put("id",id);v.put("body",body);v.put("stamp",System.currentTimeMillis());
            v.put("route","CLIP".equals(route)?"电脑剪贴板":"电脑光标");
            db.replaceOrThrow("sent",null,v);
        }catch(Exception e){toast("手机历史记录写入失败");}
    }
    private void copyPhone(String s){
        ((ClipboardManager)getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText("声桥",s));
        toast("已复制到手机剪贴板");
    }
    private void showHistory(){
        historyOpen=true;
        ArrayList<String> entries=new ArrayList<>(),bodies=new ArrayList<>();
        SimpleDateFormat fmt=new SimpleDateFormat("yyyy-MM-dd  HH:mm",Locale.getDefault());
        try(Cursor c=db.rawQuery("SELECT stamp,body,route FROM sent ORDER BY stamp DESC",null)){
            while(c.moveToNext()){
                String body=c.getString(1);
                entries.add(fmt.format(new Date(c.getLong(0)))+"  ·  "+c.getString(2)+"\n"+body);
                bodies.add(body);
            }
        }
        AlertDialog.Builder dialog=new AlertDialog.Builder(this).setTitle(entries.isEmpty()?"发送历史":"发送历史 · 点按复制");
        if(entries.isEmpty())dialog.setMessage("已同步或发送的文字会保存在这里。");
        else {
            dialog.setItems(entries.toArray(new String[0]),(d,i)->copyPhone(bodies.get(i)));
            dialog.setNeutralButton("清空本机历史",(d,i)->new AlertDialog.Builder(this)
                .setMessage("只清空这部手机上的历史记录？").setNegativeButton("取消",null)
                .setPositiveButton("清空",(a,b)->db.delete("sent",null,null)).show());
        }
        dialog.setPositiveButton("关闭",null).setOnDismissListener(d->historyOpen=false).show();
    }
}
