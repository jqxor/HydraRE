package com.hydrare.capture;

import android.content.Context;
import android.content.pm.PackageInfo;
import android.os.Build;
import org.json.JSONObject;

// EnvironmentProbe is executed through app_process (CLASSPATH=<installed apk>)
// by HydraRe before a task. It reports the device facts the host uses to decide
// whether the registered environment still matches the live device. It reads
// only public build/package data and never writes device state.
public final class EnvironmentProbe {
    public static void main(String[] args) {
        try {
            JSONObject out = new JSONObject();
            out.put("package", "com.hydrare.capture");
            out.put("sdk", Build.VERSION.SDK_INT);
            out.put("release", Build.VERSION.RELEASE == null ? "" : Build.VERSION.RELEASE);
            out.put("model", Build.MODEL == null ? "" : Build.MODEL);
            out.put("manufacturer", Build.MANUFACTURER == null ? "" : Build.MANUFACTURER);
            out.put("device", Build.DEVICE == null ? "" : Build.DEVICE);
            out.put("fingerprint", Build.FINGERPRINT == null ? "" : Build.FINGERPRINT);
            out.put("abi", Build.SUPPORTED_ABIS != null && Build.SUPPORTED_ABIS.length > 0 ? Build.SUPPORTED_ABIS[0] : "");
            out.put("uid", android.os.Process.myUid());
            out.put("versionCode", versionCode());
            System.out.println("hydrare_env=" + out);
        } catch (Throwable error) {
            System.err.println("hydrare_env_unavailable:" + error.getClass().getSimpleName());
            System.exit(1);
        }
        System.exit(0);
    }

    private static long versionCode() {
        try {
            Class<?> thread = Class.forName("android.app.ActivityThread");
            Object main = thread.getMethod("systemMain").invoke(null);
            Context context = (Context) thread.getMethod("getSystemContext").invoke(main);
            PackageInfo info = context.getPackageManager().getPackageInfo("com.hydrare.capture", 0);
            return Build.VERSION.SDK_INT >= 28 ? info.getLongVersionCode() : info.versionCode;
        } catch (Throwable ignored) {
            return 0;
        }
    }
}
