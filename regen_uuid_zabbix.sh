#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 1 ]]; then
  echo "Uso: $0 <file.yaml> [--dry-run]"
  exit 1
fi

FILE=$1
DRY=${2:-}
[[ -f "$FILE" ]] || { echo "Errore: file non trovato: $FILE" >&2; exit 2; }

TMP="$(mktemp)"
awk '
function gen_uuid(   cmd,u){
  while (1) {
    cmd="uuidgen"
    cmd | getline u
    close(cmd)
    gsub("-","",u); u=tolower(u)
    if (!(u in seen)) { seen[u]=1; return u }
  }
}
function lspace(s){ match(s,/^[ ]*/); return RLENGTH }

{
  if ($0 ~ /^[[:space:]]*template_groups:[[:space:]]*$/) { in_tg=1; tg_indent=lspace($0); print; next }
  if (in_tg && $0 ~ /^[[:space:]]*[A-Za-z_][A-Za-z0-9_]*:[[:space:]]*$/ && lspace($0) <= tg_indent) { in_tg=0 }

  if (!in_tg && $0 ~ /^[[:space:]-]*uuid:[[:space:]]*/) {
    sub(/uuid:[[:space:]]*.*/, "uuid: " gen_uuid())
  }
  print
}' "$FILE" > "$TMP"

# Verifica duplicati
TOT=$(grep -oE "uuid:[[:space:]]*[0-9a-f]{32}" "$TMP" | wc -l | tr -d " ")
UNI=$(grep -oE "uuid:[[:space:]]*[0-9a-f]{32}" "$TMP" | sed -E "s/.*uuid:[[:space:]]*//" | sort -u | wc -l | tr -d " ")

if [[ "$DRY" == "--dry-run" ]]; then
  echo "Dry-run: UUID totali: $TOT | unici: $UNI"
  diff -u "$FILE" "$TMP" | sed -n "1,120p" || true
  rm -f "$TMP"
  exit 0
fi

if [[ "$TOT" -ne "$UNI" ]]; then
  echo "ERRORE: trovati UUID duplicati dopo la rigenerazione. Nessuna modifica applicata." >&2
  rm -f "$TMP"
  exit 3
fi

cp -f "$FILE" "${FILE}.bak"
mv -f "$TMP" "$FILE"
echo "OK: rigenerati $TOT UUID (tutti unici). Backup: ${FILE}.bak"