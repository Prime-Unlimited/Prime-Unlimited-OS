package com.primeunlimited.remotetouchfx;

import android.app.*;
import android.content.*;
import android.graphics.Color;
import android.net.wifi.WifiManager;
import android.os.Bundle;
import android.text.InputType;
import android.view.*;
import android.webkit.*;
import android.webkit.JavascriptInterface;
import android.widget.*;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.*;
import java.util.regex.*;

public final class MainActivity extends Activity {
    private static final int DISCOVERY_PORT = 9138;
    private final ExecutorService worker = Executors.newSingleThreadExecutor();
    private FrameLayout root;
    private TextView status;
    private WifiManager.MulticastLock multicastLock;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        getWindow().getDecorView().setSystemUiVisibility(5894);
        root = new FrameLayout(this);
        LinearLayout search = new LinearLayout(this);
        search.setOrientation(LinearLayout.VERTICAL); search.setGravity(Gravity.CENTER); search.setBackgroundColor(Color.rgb(16,21,29)); search.setPadding(80,40,80,40);
        TextView title = label("REMOTE TOUCH FX", 34, Color.WHITE); search.addView(title);
        status = label("Suche Prime-Geräte im WLAN …", 18, Color.rgb(174,187,197)); search.addView(status);
        Button retry = new Button(this); retry.setText("ERNEUT SUCHEN"); retry.setOnClickListener(v -> discover()); search.addView(retry, new LinearLayout.LayoutParams(320,80));
        root.addView(search, new FrameLayout.LayoutParams(-1,-1)); setContentView(root);
        WifiManager wifi = (WifiManager)getApplicationContext().getSystemService(WIFI_SERVICE);
        multicastLock = wifi.createMulticastLock("prime-touch-fx"); multicastLock.setReferenceCounted(false); multicastLock.acquire();
        discover();
    }

    private TextView label(String text, int sp, int color) { TextView view = new TextView(this); view.setText(text); view.setTextSize(sp); view.setTextColor(color); view.setGravity(Gravity.CENTER); view.setPadding(10,20,10,20); return view; }

    private void discover() {
        status.setText("Suche Prime-Geräte im WLAN …");
        worker.submit(() -> {
            try (DatagramSocket socket = new DatagramSocket()) {
                socket.setBroadcast(true); socket.setSoTimeout(3500);
                byte[] query = "PU_TOUCH_FX_DISCOVER_V1".getBytes(StandardCharsets.US_ASCII);
                socket.send(new DatagramPacket(query, query.length, InetAddress.getByName("255.255.255.255"), DISCOVERY_PORT));
                byte[] buffer = new byte[2048]; DatagramPacket response = new DatagramPacket(buffer, buffer.length); socket.receive(response);
                String json = new String(response.getData(), 0, response.getLength(), StandardCharsets.UTF_8);
                if (!json.contains("remote-touch-fx")) throw new IOException("unexpected response");
                String host = response.getAddress().getHostAddress(); runOnUiThread(() -> deviceFound(host, 9139));
            } catch (Exception error) { runOnUiThread(() -> status.setText("Kein Prime mit aktivem Remote Touch FX gefunden.")); }
        });
    }

    private void deviceFound(String host, int port) {
        status.setText("Prime gefunden: " + host);
        String saved = getPreferences(MODE_PRIVATE).getString("token_" + host, "");
        if (!saved.isEmpty()) { openController(host, port, saved); return; }
        EditText code = new EditText(this); code.setHint("6-stelliger Code"); code.setInputType(InputType.TYPE_CLASS_NUMBER); code.setGravity(Gravity.CENTER); code.setTextSize(28);
        new AlertDialog.Builder(this).setTitle("Prime koppeln").setMessage("Auf dem Prime Pairing starten und den Code eingeben.").setView(code)
            .setPositiveButton("Koppeln", (dialog, which) -> pair(host, port, code.getText().toString())).setNegativeButton("Abbrechen", null).show();
    }

    private void pair(String host, int port, String code) {
        status.setText("Kopplung läuft …"); worker.submit(() -> {
            try {
                URL url = new URL("http://" + host + ":" + port + "/v1/pair"); HttpURLConnection connection = (HttpURLConnection)url.openConnection();
                connection.setRequestMethod("POST"); connection.setDoOutput(true); connection.setConnectTimeout(2500); connection.setReadTimeout(2500);
                byte[] body = ("{\"code\":\"" + code.replaceAll("[^0-9]", "") + "\"}").getBytes(StandardCharsets.UTF_8);
                connection.setFixedLengthStreamingMode(body.length); connection.setRequestProperty("Content-Type", "application/json"); connection.getOutputStream().write(body);
                if (connection.getResponseCode() != 201) throw new IOException("pairing rejected");
                String response = readAll(connection.getInputStream()); Matcher match = Pattern.compile("\\\"token\\\":\\\"([0-9a-f]{64})\\\"").matcher(response);
                if (!match.find()) throw new IOException("missing token"); String token = match.group(1);
                getPreferences(MODE_PRIVATE).edit().putString("token_" + host, token).apply(); runOnUiThread(() -> openController(host, port, token));
            } catch (Exception error) { runOnUiThread(() -> status.setText("Kopplung fehlgeschlagen. Code prüfen und erneut suchen.")); }
        });
    }

    private void openController(String host, int port, String token) {
        WebView web = new WebView(this); web.setBackgroundColor(Color.rgb(16,21,29)); WebSettings settings = web.getSettings(); settings.setJavaScriptEnabled(true); settings.setDomStorageEnabled(true); settings.setCacheMode(WebSettings.LOAD_NO_CACHE);
        web.setWebViewClient(new WebViewClient() { @Override public void onReceivedHttpError(WebView view, WebResourceRequest request, WebResourceResponse response) { if (response.getStatusCode() == 401) getPreferences(MODE_PRIVATE).edit().remove("token_" + host).apply(); } });
        web.addJavascriptInterface(new Object() {
            @JavascriptInterface public void close() { runOnUiThread(() -> finishAndRemoveTask()); }
            @JavascriptInterface public void pairingLost() { runOnUiThread(() -> { getPreferences(MODE_PRIVATE).edit().remove("token_" + host).apply(); recreate(); }); }
        }, "NativeApp");
        root.removeAllViews(); root.addView(web, new FrameLayout.LayoutParams(-1,-1)); web.loadUrl("http://" + host + ":" + port + "/?token=" + token);
    }

    private static String readAll(InputStream input) throws IOException { ByteArrayOutputStream out = new ByteArrayOutputStream(); byte[] buffer = new byte[4096]; for (int n; (n=input.read(buffer))>0;) out.write(buffer,0,n); return out.toString("UTF-8"); }
    @Override protected void onDestroy() { worker.shutdownNow(); if (multicastLock != null && multicastLock.isHeld()) multicastLock.release(); super.onDestroy(); }
}
