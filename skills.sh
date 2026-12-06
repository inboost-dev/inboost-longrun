#!/usr/bin/env bash
# InBoost LongRun Community Skills Discovery & Indexer (skills.sh compatible)
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SKILLS_DIR="${SCRIPT_DIR}/skills"
MANIFEST_FILE="${SCRIPT_DIR}/.skills.json"
INDEX_FILE="${SCRIPT_DIR}/skills.index.json"

if ! command -v python3 >/dev/null 2>&1; then
  echo "Error: python3 is required to run skills.sh." >&2
  exit 1
fi

show_help() {
  cat <<'EOF'
InBoost LongRun Skills Discovery CLI (skills.sh compatible)

Usage:
  ./skills.sh list              List registered skills
  ./skills.sh find <query>      Search skills by keyword
  ./skills.sh info <skill>      Print full SKILL.md for a skill
  ./skills.sh index             Generate progressive-disclosure skills.index.json
  ./skills.sh --help            Show this help

Vercel Labs skills.sh:
  npx skills add inboost-dev/inboost-longrun
EOF
}

cmd_list() {
  python3 - "$MANIFEST_FILE" <<'PY'
import json, pathlib, sys
manifest = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
for s in manifest.get("skills", []):
    print(f"{s['name']} [{s.get('category', 'general')}]: {s.get('description', '')}")
PY
}

cmd_find() {
  local query="${1:-}"
  if [ -z "$query" ]; then
    echo "Usage: ./skills.sh find <query>" >&2
    exit 1
  fi
  python3 - "$MANIFEST_FILE" "$query" <<'PY'
import json, pathlib, sys
manifest = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
q = sys.argv[2].lower()
hits = [
    s for s in manifest.get("skills", [])
    if q in f"{s['name']} {s.get('category', '')} {s.get('description', '')} {' '.join(s.get('tags', []))}".lower()
]
if not hits:
    print(f"No skills found matching '{sys.argv[2]}'.")
else:
    for s in hits:
        print(f"- {s['name']} ({s.get('category', 'general')}): {s.get('description', '')}")
PY
}

cmd_info() {
  local name="${1:-}"
  if [ -z "$name" ]; then
    echo "Usage: ./skills.sh info <skill>" >&2
    exit 1
  fi
  case "$name" in
    *$'\n'*|*$'\r'*|*..*)
      echo "Invalid skill name: $name" >&2
      exit 1
      ;;
  esac
  if [[ ! "$name" =~ ^[a-z0-9-]+$ ]]; then
    echo "Invalid skill name: $name" >&2
    exit 1
  fi
  local skill_file="${SKILLS_DIR}/${name}/SKILL.md"
  if [ ! -f "$skill_file" ]; then
    echo "Skill '${name}' not found at ${skill_file}" >&2
    exit 1
  fi
  cat "$skill_file"
}

cmd_index() {
  python3 - "$SKILLS_DIR" "$INDEX_FILE" <<'PY'
import json, pathlib, re, sys

skills_dir = pathlib.Path(sys.argv[1])
index_file = pathlib.Path(sys.argv[2])
entries = []

for skill_dir in sorted(skills_dir.iterdir()):
    sf = skill_dir / "SKILL.md"
    if not (skill_dir.is_dir() and sf.is_file()):
        continue
    text = sf.read_text(encoding="utf-8")
    name = skill_dir.name
    desc = ""
    category = "general"
    tags = []
    fm = re.match(r"^---\n(.*?)\n---", text, re.DOTALL)
    if fm:
        for line in fm.group(1).splitlines():
            if line.startswith("name:"):
                name = line.split(":", 1)[1].strip().strip("\"'")
            elif line.startswith("description:"):
                desc = line.split(":", 1)[1].strip().strip("\"'")
            elif line.startswith("category:"):
                category = line.split(":", 1)[1].strip().strip("\"'")
            elif line.startswith("tags:"):
                raw = line.split(":", 1)[1].strip().strip("[]")
                tags = [t.strip().strip("\"'") for t in raw.split(",") if t.strip()]
    entries.append({
        "name": name,
        "category": category,
        "description": desc,
        "tags": tags,
        "path": f"skills/{skill_dir.name}/SKILL.md",
        "bytes": len(text.encode("utf-8")),
    })

payload = {
    "schema": "https://skills.sh/schema/index-v1.json",
    "progressive_disclosure": True,
    "count": len(entries),
    "skills": entries,
}
index_file.write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")
print(f"Indexed {len(entries)} skill(s) into {index_file}")
PY
}

case "${1:-list}" in
  list) cmd_list ;;
  find) shift; cmd_find "${1:-}" ;;
  info) shift; cmd_info "${1:-}" ;;
  index) cmd_index ;;
  -h|--help|help) show_help ;;
  *) show_help; exit 1 ;;
esac
