#!/usr/bin/env bash
set -u

cd "$CLAUDE_PROJECT_DIR" || exit 2

tries_file="/tmp/check-schleuse.tries"
log_file="/tmp/check-schleuse.log"

if bash scripts/check.sh > "$log_file" 2>&1 < /dev/null; then
  rm -f "$tries_file"
  exit 0
fi

echo try >> "$tries_file"
if [ "$(wc -l < "$tries_file")" -gt 3 ]; then
  rm -f "$tries_file"
  echo '{"systemMessage": "scripts/check.sh is still failing after three tries"}'
  exit 0
fi

echo "scripts/check.sh failed:" >&2
tail -n 80 "$log_file" | tail -c 8000 >&2
echo "If a check is wrong or you can't reach something, don't work around it. Say what's blocking you." >&2
echo "Checks failed"
exit 2
