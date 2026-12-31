#!/bin/sh
# Puts small copies of test pictures in the log, between markers, for looking at them without downloading.
for f in shots/*.png; do [ -f "$f" ] || continue; echo "PICTURE $(basename "$f" .png)"; python3 - "$f" <<'P' || python - "$f"
import base64, io, sys
from PIL import Image
i = Image.open(sys.argv[1]).convert('RGB'); i.thumbnail((900, 900)); b = io.BytesIO(); i.save(b, 'JPEG', quality=55); s = base64.b64encode(b.getvalue()).decode()
print('\n'.join(s[k:k + 4000] for k in range(0, len(s), 4000))); print('END')
P
done
