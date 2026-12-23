#!/usr/bin/env bash
# Register this extracted copy in the current user's Open With menu.
set -euo pipefail
cd "$(dirname "$0")"
data=${XDG_DATA_HOME:-"$HOME/.local/share"}
mkdir -p "$data/applications" "$data/mime/packages"
cat > "$data/mime/packages/sail-rela.xml" <<'XML'
<mime-info xmlns="http://www.freedesktop.org/standards/shared-mime-info">
  <mime-type type="application/x-rela">
    <comment>rela document</comment>
    <glob pattern="*.rela"/>
  </mime-type>
</mime-info>
XML
exe="$PWD/rela-sail-desktop"
if [[ $exe == *['"\$%`']* || $exe == *$'\n'* ]]; then
  echo "Move Sail to a simpler folder name and try again." >&2
  exit 1
fi
cat > "$data/applications/sail-desktop.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=Sail Desktop
Exec="$exe" %f
Terminal=false
MimeType=application/x-rela;
DESKTOP
update-mime-database "$data/mime"
update-desktop-database "$data/applications"
