#!/usr/bin/env bash
# aion-llm-bot (Aion 7.3 line) container entrypoint.
#
# The 99MaxAE 7.3 server reads:
#   AL-Game/config/main/*.properties + network/*.properties  (defaults)
#   AL-Game/config/mygs.properties                           (override, last key wins)
#   AL-Login/config/myls.properties, AL-Chat/config/mycs.properties (same idea)
# This script writes only the my*.properties overrides from the environment,
# waits for MySQL, creates the two databases on the first start, then runs the
# chat server, the login server, the LLM gateway and the game server. If any
# one exits the container stops.
set -euo pipefail

AION_HOME=${AION_HOME:-/opt/aion}
GATEWAY_HOME=${GATEWAY_HOME:-/opt/gateway}
DB_HOST=${AION_DB_HOST:-mysql}
DB_PORT=${AION_DB_PORT:-3306}
DB_USER=${AION_DB_USER:-aion}
DB_PASSWORD=${AION_DB_PASSWORD:-aion}
GS_PASSWORD=${AION_GS_PASSWORD:-aion-gs}
CS_PASSWORD=${AION_CS_PASSWORD:-aion-cs}
REALM_ADDRESS=${REALM_ADDRESS:-127.0.0.1}
GS_ID=${AION_GS_ID:-1}
LLM_URL=${AION_LLM_URL:-http://127.0.0.1:8790/aion/events}
LLM_LISTEN=${AION_LLM_LISTEN:-:8790}
LLM_TOKEN=${AION_LLM_TOKEN:-}
GAME_JAVA_OPTS=${AION_GAME_JAVA_OPTS:--Xms512m -Xmx2048m}
LOGIN_JAVA_OPTS=${AION_LOGIN_JAVA_OPTS:--Xms128m -Xmx512m}
CHAT_JAVA_OPTS=${AION_CHAT_JAVA_OPTS:--Xms128m -Xmx512m}
DB_INIT=${AION_DB_INIT:-1}

log() { printf '[aion-llm-bot-73] %s\n' "$*"; }

jdbc() { printf 'jdbc:mysql://%s:%s/%s?useUnicode=true&characterEncoding=UTF-8' "$DB_HOST" "$DB_PORT" "$1"; }

write_overrides() {
    local file=$1; shift
    mkdir -p "$(dirname "$file")"
    : > "$file"
    for line in "$@"; do
        printf '%s\n' "$line" >> "$file"
    done
}

# 1. Overrides (in mysql client form the properties files are plain KEY=VALUE).
write_overrides "$AION_HOME/AL-Chat/config/mycs.properties" \
    "chatserver.network.client.address = ${CHAT_ADDRESS:-0.0.0.0:10241}" \
    "chatserver.network.gameserver.address = 127.0.0.1:9021" \
    "chatserver.network.gameserver.password = $CS_PASSWORD" \
    "chatserver.log.chat = false"

write_overrides "$AION_HOME/AL-Login/config/myls.properties" \
    "database.url = $(jdbc al_server_ls)" \
    "database.user = $DB_USER" \
    "database.password = $DB_PASSWORD" \
    "loginserver.network.client.port = 2106" \
    "loginserver.network.client.host = *" \
    "loginserver.network.gameserver.host = *" \
    "loginserver.network.gameserver.port = 9014"

write_overrides "$AION_HOME/AL-Game/config/mygs.properties" \
    "database.url = $(jdbc al_server_gs)" \
    "database.user = $DB_USER" \
    "database.password = $DB_PASSWORD" \
    "loginserver.database.name = al_server_ls" \
    "gameserver.network.client.host = ${REALM_ADDRESS}" \
    "gameserver.network.client.port = 7777" \
    "gameserver.network.login.address = 127.0.0.1:9014" \
    "gameserver.network.login.gsid = $GS_ID" \
    "gameserver.network.login.password = $GS_PASSWORD" \
    "gameserver.network.chat.address = 127.0.0.1:9021" \
    "gameserver.network.chat.password = $CS_PASSWORD" \
    "gameserver.chatserver.enable = true" \
    "gameserver.lang = en" \
    "gameserver.country.code = 5" \
    "gameserver.playerbot.llm.enable = ${AION_PLAYERBOT_LLM_ENABLE:-true}" \
    "gameserver.playerbot.llm.url = $LLM_URL" \
    "gameserver.playerbot.llm.token = $LLM_TOKEN" \
    "gameserver.playerbot.llm.timeout_ms = ${AION_LLM_TIMEOUT_MS:-3000}" \
    "gameserver.playerbot.ai.enable = ${AION_PLAYERBOT_AI_ENABLE:-false}" \
    "gameserver.playerbot.bots = ${AION_PLAYERBOT_BOTS:-Alice:0:0:10,Brutus:1:1:10}"

# The game server advertises IPConfig.getDefaultAddress() (and per-range
# address) to clients/loginserver/chat server as the reachable address: rewrite
# the stock ipconfig.xml default to REALM_ADDRESS so a containerised server
# tells clients where to connect.
if [ -f "$AION_HOME/AL-Game/config/network/ipconfig.xml" ]; then
    sed -i -E "s|<ipconfig default=\"[^\"]*\"|<ipconfig default=\"${REALM_ADDRESS}\"|" \
        "$AION_HOME/AL-Game/config/network/ipconfig.xml"
fi

# 2. Database: wait for MySQL, create the two databases on the first start.
#    A database that already has tables is left alone.
if [ "$DB_INIT" = "1" ]; then
    log "waiting for MySQL at $DB_HOST:$DB_PORT"
    until mysqladmin --protocol=tcp -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" -p"$DB_PASSWORD" ping >/dev/null 2>&1; do
        sleep 2
    done
    log "MySQL is up; creating databases if missing"
    MYSQL=(mysql --protocol=tcp -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" -p"$DB_PASSWORD")
    "${MYSQL[@]}" -e "CREATE DATABASE IF NOT EXISTS al_server_gs CHARACTER SET utf8 COLLATE utf8_general_ci; CREATE DATABASE IF NOT EXISTS al_server_ls CHARACTER SET utf8 COLLATE utf8_general_ci;"

    for pair in "al_server_gs:$AION_HOME/AL-Game/sql/al_server_gs.sql" "al_server_ls:$AION_HOME/AL-Login/sql/al_server_ls.sql"; do
        db=${pair%%:*}
        sql=${pair#*:}
        if [ ! -f "$sql" ]; then
            log "no schema at $sql, skipping $db"
            continue
        fi
        tables=$("${MYSQL[@]}" -N -B -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='$db';" 2>/dev/null | tail -1 | tr -d '[:space:]')
        if [ "${tables:-0}" = "0" ]; then
            log "importing $sql into $db"
            "${MYSQL[@]}" "$db" < "$sql"
        fi
    done

    # The login server only lets in game servers listed in its gameservers
    # table (password + IP mask); "*" accepts whichever address the container
    # has on this network.
    "${MYSQL[@]}" al_server_ls -e \
        "INSERT INTO gameservers (id, mask, password) VALUES ($GS_ID, '*', '$GS_PASSWORD') ON DUPLICATE KEY UPDATE password = VALUES(password), mask = VALUES(mask);"
fi

# 3. Servers. Each one logs to <dir>/log/console.log (the stock layout; a
#    compose volume can keep AL-Game/log) and the entrypoint tails those logs
#    to stdout; the gateway runs next to them and answers the game server's
#    POSTs on $LLM_LISTEN.
pids=()
TAIL_PID=""
start_server() {
    local name=$1 dir=$2 opts=$3 main=$4
    log "starting $name"
    (
        cd "$AION_HOME/$dir"
        mkdir -p log
        # shellcheck disable=SC2086
        exec java $opts -cp "libs/*" "$main" > "log/console.log" 2>&1
    ) &
    pids+=("$!")
}

start_server chat-server AL-Chat "$CHAT_JAVA_OPTS" com.aionemu.chatserver.ChatServer
sleep 2
start_server login-server AL-Login "$LOGIN_JAVA_OPTS" com.aionemu.loginserver.LoginServer
sleep 2

log "starting gateway (aion events on $LLM_LISTEN)"
(
    cd "$GATEWAY_HOME"
    exec env AION_LLM_AION_LISTEN="$LLM_LISTEN" \
        AION_LLM_AION_TOKEN="$LLM_TOKEN" \
        AION_LLM_AION_COMMANDS_FILE="${AION_LLM_COMMANDS_FILE:-$AION_HOME/AL-Game/bot-commands.txt}" \
        AION_LLM_MCP_LISTEN="${AION_LLM_MCP_LISTEN:-127.0.0.1:8788}" \
        AION_LLM_ALLOW_BEHAVIOR="${AION_LLM_ALLOW_BEHAVIOR:-}" \
        AION_LLM_WEBUI_PASSWORD="${AION_LLM_WEBUI_PASSWORD:-aionllm}" \
        ./gateway
) &
pids+=("$!")

start_server game-server AL-Game "$GAME_JAVA_OPTS" com.aionemu.gameserver.GameServer

# Follow the three console logs on stdout (docker logs); tail dies with the
# container and is not waited on below.
tail -n +1 -F "$AION_HOME"/AL-Chat/log/console.log \
    "$AION_HOME"/AL-Login/log/console.log \
    "$AION_HOME"/AL-Game/log/console.log 2>/dev/null &
TAIL_PID=$!

# 4. Signal and exit handling: a SIGTERM from `docker stop` or one child
#    exiting stops the others.
stop_all() {
    log "stopping ${pids[*]}"
    kill "${pids[@]}" 2>/dev/null || true
    [ -n "$TAIL_PID" ] && kill "$TAIL_PID" 2>/dev/null || true
}
trap 'stop_all; wait; exit 0' TERM INT
wait -n || true
log "a process exited, stopping the container"
stop_all
wait
