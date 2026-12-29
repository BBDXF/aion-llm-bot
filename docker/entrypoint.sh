#!/usr/bin/env bash
# aion-llm-bot container entrypoint.
#
# Prepares the servers' override files (config/my*.properties are read after
# config/main and config/network, so nothing here edits the stock files) from
# the environment, waits for MySQL, creates the databases on the first start,
# then runs the chat server, the login server, the game server and the LLM
# gateway. If any one exits the container stops.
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
CHAT_LANGUAGE=${AION_CHAT_LANGUAGE:-EN}
GAME_JAVA_OPTS=${AION_GAME_JAVA_OPTS:--Xms512m -Xmx2048m}
LOGIN_JAVA_OPTS=${AION_LOGIN_JAVA_OPTS:--Xms128m -Xmx512m}
CHAT_JAVA_OPTS=${AION_CHAT_JAVA_OPTS:--Xms128m -Xmx512m}
DB_INIT=${AION_DB_INIT:-1}

log() { printf '[aion-llm-bot] %s\n' "$*"; }

jdbc() { printf 'jdbc:mysql://%s:%s/%s?serverTimezone=&characterEncoding=UTF-8' "$DB_HOST" "$DB_PORT" "$1"; }

# 1. Stock config overrides. The database URL is shared by all three servers;
#    the chatserver links, chat language, playerbot population and the LLM
#    bridge are game-server properties.
write_overrides() {
    local file=$1; shift
    mkdir -p "$(dirname "$file")"
    : > "$file"
    for line in "$@"; do
        printf '%s\n' "$line" >> "$file"
    done
}

write_overrides "$AION_HOME/chat-server/config/mycs.properties" \
    "database.url = $(jdbc aion_cs)" \
    "database.user = $DB_USER" \
    "database.password = $DB_PASSWORD" \
    "chatserver.network.gameserver.password = $CS_PASSWORD" \
    "chatserver.network.client.connect_address = ${CHAT_ADDRESS:-0.0.0.0:10241}"

write_overrides "$AION_HOME/login-server/config/myls.properties" \
    "database.url = $(jdbc aion_ls)" \
    "database.user = $DB_USER" \
    "database.password = $DB_PASSWORD"

write_overrides "$AION_HOME/game-server/config/mygs.properties" \
    "database.url = $(jdbc aion_gs)" \
    "database.user = $DB_USER" \
    "database.password = $DB_PASSWORD" \
    "gameserver.network.client.connect_address = ${REALM_ADDRESS}:7777" \
    "gameserver.network.login.address = 127.0.0.1:9014" \
    "gameserver.network.login.gsid = $GS_ID" \
    "gameserver.network.login.password = $GS_PASSWORD" \
    "gameserver.chatserver.enable = true" \
    "gameserver.network.chat.address = 127.0.0.1:9021" \
    "gameserver.network.chat.password = $CS_PASSWORD" \
    "gameserver.playerbot.chat.language = $CHAT_LANGUAGE" \
    "gameserver.playerbot.llm.enable = true" \
    "gameserver.playerbot.llm.url = $LLM_URL" \
    "gameserver.playerbot.llm.token = $LLM_TOKEN" \
    "gameserver.playerbot.llm.timeout_ms = ${AION_LLM_TIMEOUT_MS:-3000}" \
    "gameserver.playerbot.populate = ${AION_PLAYERBOT_POPULATE:-AUTO}" \
    "gameserver.playerbot.addon.port = ${AION_ADDON_PORT:-7790}"

# 2. Database: wait for MySQL, then create/update the three databases on the
#    first start (aion_gs.sql / aion_ls.sql / aion_cs.sql from the server
#    checkout). A database that already has tables is left alone.
if [ "$DB_INIT" = "1" ]; then
    log "waiting for MySQL at $DB_HOST:$DB_PORT"
    until mysqladmin --protocol=tcp -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" -p"$DB_PASSWORD" ping >/dev/null 2>&1; do
        sleep 2
    done
    log "MySQL is up; creating databases if missing"
    MYSQL=(mysql --protocol=tcp -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" -p"$DB_PASSWORD")
    "${MYSQL[@]}" -e "CREATE DATABASE IF NOT EXISTS aion_gs; CREATE DATABASE IF NOT EXISTS aion_ls; CREATE DATABASE IF NOT EXISTS aion_cs;"

    for pair in "aion_gs:$AION_HOME/game-server/sql/aion_gs.sql" "aion_ls:$AION_HOME/login-server/sql/aion_ls.sql" "aion_cs:$AION_HOME/chat-server/sql/aion_cs.sql"; do
        db=${pair%%:*}
        sql=${pair#*:}
        if [ ! -f "$sql" ]; then
            log "no schema at $sql, skipping $db"
            continue
        fi
        tables=$("${MYSQL[@]}" -N -B -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='$db';")
        if [ "${tables:-0}" -eq 0 ]; then
            log "importing $sql into $db"
            "${MYSQL[@]}" "$db" < "$sql"
        fi
    done

    # The login server only lets in game servers listed in its gameservers
    # table, with the same password the game server sends (config
    # gameserver.network.login.password) and an IP mask its address matches;
    # "*.*.*.*" accepts whichever address the container has on the network.
    "${MYSQL[@]}" aion_ls -e \
        "INSERT INTO gameservers (id, mask, password) VALUES ($GS_ID, '*.*.*.*', '$GS_PASSWORD') ON DUPLICATE KEY UPDATE password = VALUES(password), mask = VALUES(mask);"
fi

# 3. Servers. Their logs are the container's stdout; the gateway's log goes to
#    its own log line and the web dashboard's ring buffer.
pids=()
start_server() {
    local name=$1 dir=$2 opts=$3
    log "starting $name"
    (
        cd "$AION_HOME/$dir"
        # shellcheck disable=SC2086
        exec java $opts -cp "libs/*" "$4"
    ) &
    pids+=("$!")
}

start_server chat-server chat-server "$CHAT_JAVA_OPTS" com.aionemu.chatserver.ChatServer
sleep 2
start_server login-server login-server "$LOGIN_JAVA_OPTS" com.aionemu.loginserver.LoginServer
sleep 2

log "starting gateway (aion events on $LLM_LISTEN)"
(
    cd "$GATEWAY_HOME"
    exec env AION_LLM_AION_LISTEN="$LLM_LISTEN" \
        AION_LLM_AION_TOKEN="$LLM_TOKEN" \
        AION_LLM_AION_COMMANDS_FILE="${AION_LLM_COMMANDS_FILE:-$AION_HOME/game-server/bot-commands.txt}" \
        AION_LLM_MCP_LISTEN="${AION_LLM_MCP_LISTEN:-127.0.0.1:8788}" \
        AION_LLM_ALLOW_BEHAVIOR="${AION_LLM_ALLOW_BEHAVIOR:-}" \
        ./gateway
) &
pids+=("$!")

start_server game-server game-server "$GAME_JAVA_OPTS" com.aionemu.gameserver.GameServer

# 4. Signal and exit handling: a SIGTERM from `docker stop` or one child
#    exiting stops the others.
stop_all() {
    log "stopping ${pids[*]}"
    kill "${pids[@]}" 2>/dev/null || true
}
trap 'stop_all; wait; exit 0' TERM INT
wait -n || true
log "a process exited, stopping the container"
stop_all
wait
