package xyz.etworks.thistle.mail;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;

final class Notes {
    static void show(Context c, String title, String text) {
        NotificationManager m = c.getSystemService(NotificationManager.class);
        m.createNotificationChannel(new NotificationChannel("mail", "New mail", NotificationManager.IMPORTANCE_DEFAULT));
        PendingIntent open = PendingIntent.getActivity(c, 0, new Intent(c, MainActivity.class), PendingIntent.FLAG_IMMUTABLE);
        m.notify((int) (System.nanoTime() / 1000), new Notification.Builder(c, "mail").setSmallIcon(R.drawable.note).setColor(0xffc46b78).setContentTitle(title).setContentText(text).setContentIntent(open).setAutoCancel(true).setGroup("mail").build());
    }
}
