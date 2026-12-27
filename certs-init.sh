#!/bin/sh

set -e
if [ ! -f "/etc/letsencrypt/live/$DOMAIN/fullchain.pem" ]; then
  certbot certonly --standalone -d "$DOMAIN" \
    --email "$EMAIL" --agree-tos --no-eff-email -n \
    --server https://dv.acme-v02.api.pki.goog/directory \
    --eab-kid "$EAB_KID" --eab-hmac-key "$EAB_HMAC"
else
  certbot renew --standalone -q
fi
