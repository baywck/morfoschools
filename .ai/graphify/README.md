# Graphify Local Setup

Graphify installed locally in project virtualenv:

```bash
.ai/tools/graphify-venv/bin/graphify --help
```

Also installed as Pi skill globally:

```text
/home/bayw/.pi/agent/skills/graphify/SKILL.md
```

Suggested commands from project root:

```bash
# Build/update code graph without LLM community labeling
.ai/tools/graphify-venv/bin/graphify update . --no-cluster

# Query after a graph exists
.ai/tools/graphify-venv/bin/graphify query "show the exam blueprint flow" --graph graphify-out/graph.json

# Obsidian export: use graphify --help/current docs for exact export flag in this installed version.
```
