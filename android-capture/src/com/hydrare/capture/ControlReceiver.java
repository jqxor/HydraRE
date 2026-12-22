package com.hydrare.capture;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

// Read-only shutdown confirmation, restricted to Android DUMP permission holders.
public final class ControlReceiver extends BroadcastReceiver {
 @Override public void onReceive(Context context,Intent intent) {
  if("com.hydrare.capture.TLS_CHECK".equals(intent.getAction())) {
   CaptureConfig config=Relay.config;int port=intent.getIntExtra("port",0);String nonce=intent.getStringExtra("nonce");
   if(config==null||!config.session.equals(intent.getStringExtra("session"))||port<1024||port>65535||nonce==null||!nonce.matches("[a-f0-9]{32}")){setResultData("HYDRARE_INVALID");return;}
   final PendingResult pending=goAsync();TLSProbe.check(port,nonce,()->pending.finish());return;
  }
  if(!"com.hydrare.capture.STATUS".equals(intent.getAction())){setResultData("HYDRARE_UNKNOWN");return;}
  CaptureConfig config=Relay.config;
  setResultData(config==null?"HYDRARE_STOPPED":config.session.equals(intent.getStringExtra("session"))?"HYDRARE_ACTIVE":"HYDRARE_OTHER");
 }
}
