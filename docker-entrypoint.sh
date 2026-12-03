#!/usr/bin/env bash
set -euo pipefail

APP_DIR="/app"
DEFAULTS_DIR="/app/.defaults"
CONFIG_PATH="${CYBERSTRIKE_CONFIG:-/app/config/config.yaml}"
CONFIG_DIR="$(dirname "$CONFIG_PATH")"

# 1. Seed empty mounted asset directories from built-in defaults
seed_dir_if_empty() {
    local name="$1"
    local target="${APP_DIR}/${name}"
    local src="${DEFAULTS_DIR}/${name}"
    if [ ! -d "$src" ]; then
        return 0
    fi
    mkdir -p "$target"
    if [ -z "$(ls -A "$target" 2>/dev/null)" ]; then
        echo "[entrypoint] Initializing empty directory /app/${name} from defaults..."
        cp -a "${src}/." "${target}/"
    fi
}

for dir in tools roles skills agents knowledge_base; do
    seed_dir_if_empty "$dir"
done

mkdir -p "${APP_DIR}/data" "${APP_DIR}/log" "$CONFIG_DIR"

# 2. Link relative asset/data directories next to config.yaml when config lives in a subdir
# (config.Load resolves relative roles_dir/tools_dir/data paths against filepath.Dir(configPath))
if [ "$CONFIG_DIR" != "$APP_DIR" ]; then
    for dir in tools roles skills agents knowledge_base data; do
        link_path="${CONFIG_DIR}/${dir}"
        target_path="${APP_DIR}/${dir}"
        if [ -L "$link_path" ] || [ ! -e "$link_path" ]; then
            ln -sfn "$target_path" "$link_path"
        elif [ -d "$link_path" ] && [ -z "$(ls -A "$link_path" 2>/dev/null)" ]; then
            rmdir "$link_path"
            ln -sfn "$target_path" "$link_path"
        fi
    done
fi

# 3. Initialize config.yaml from config.example.yaml if absent
if [ ! -f "$CONFIG_PATH" ]; then
    echo "[entrypoint] Creating initial config at ${CONFIG_PATH}..."
    cp "${APP_DIR}/config.example.yaml" "$CONFIG_PATH"
fi

# 4. Build server arguments
ARGS=(-config "$CONFIG_PATH")
if [ "${CYBERSTRIKE_HTTP:-0}" = "1" ] || [ "${CYBERSTRIKE_HTTP:-}" = "true" ]; then
    ARGS+=(--http)
fi

if [ "$#" -gt 0 ]; then
    exec "${APP_DIR}/cyberstrike-ai" "$@"
fi

exec "${APP_DIR}/cyberstrike-ai" "${ARGS[@]}"
