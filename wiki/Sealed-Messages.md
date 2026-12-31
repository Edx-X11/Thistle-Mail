# Sealed messages

A sealed message is locked with a password before it leaves your device. Your provider, theirs and anyone in between see only that it's sealed.

1. Write your message, then press **More, Seal with a password**.
2. Tell the other person the password some other way: a call, or a Patch room.
3. They open the message in Thistle Mail and type it in.

## What it hides, and what it doesn't

The words and the attached files are locked with AES-256-GCM, using a key made from the password by PBKDF2-HMAC-SHA256 (600,000 rounds).

**Not hidden:** the subject, who wrote to whom, when, and roughly how big it was.

- The password is everything. A short or obvious one can be guessed. A few random words are good.
- Nobody can open the message without it, you included.
- The other person needs Thistle Mail.
- This isn't OpenPGP or S/MIME and doesn't work with them.
- A draft you save with your provider isn't sealed yet.
