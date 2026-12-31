#!/bin/sh
# Sets up a real Dovecot and Postfix on a throwaway Ubuntu or Debian machine, for the test against real servers. Needs root.
set -eu
export DEBIAN_FRONTEND=noninteractive
echo "postfix postfix/main_mailer_type select Local only" | debconf-set-selections; echo "postfix postfix/mailname string localhost.localdomain" | debconf-set-selections
apt-get update -qq; apt-get install -qqy postfix dovecot-imapd ssl-cert >/dev/null
useradd -m -G mail tester 2>/dev/null || true; echo tester:secret | chpasswd
cat > /etc/dovecot/conf.d/99-test.conf <<'C'
auth_username_format = %Ln
mail_location = maildir:~/Maildir
service auth {
  unix_listener /var/spool/postfix/private/auth {
    mode = 0660
    user = postfix
    group = postfix
  }
}
C
postconf -e "home_mailbox = Maildir/" "mydestination = localhost.localdomain, localhost" "smtpd_sasl_type = dovecot" "smtpd_sasl_path = private/auth" "smtpd_sasl_auth_enable = yes" "smtpd_tls_cert_file = /etc/ssl/certs/ssl-cert-snakeoil.pem" "smtpd_tls_key_file = /etc/ssl/private/ssl-cert-snakeoil.key"
postconf -M submissions/inet="submissions inet n - y - - smtpd -o smtpd_tls_wrappermode=yes"
systemctl restart dovecot postfix; sleep 3
