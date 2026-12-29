# aion-llm-bot: one container that runs the Aion 4.8 server (chat + login +
# game servers from the FayneDre/aion-server-playerbots fork with the
# server/patch/aion-llm-bridge.patch applied) next to the Go LLM gateway
# (gateway/, an Aion-adapted copy of wow-llm-ac-bot's gateway).
#
# Build context is this repository's root:
#   docker build -f docker/Dockerfile -t ghcr.io/bbdxf/aion-llm-bot:edge \
#     --build-arg AION_SRC=/path/to/aion/checkout-or-dist .
#
# AION_DIST (optional): a directory already containing the unpacked dist
# zips (game-server/ login-server/ chat-server/ with config and libs), which
# skips the Maven build. CI builds the zips and passes the directory.

FROM golang:1.25 AS gateway

WORKDIR /src/gateway
COPY gateway/go.mod gateway/go.sum ./
RUN go mod download
COPY gateway/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

# The server is built and tested by the CI workflow (mvn package); this stage
# only arranges what CI hands over: AION_DIST must hold the three unpacked
# server directories (game-server, login-server, chat-server), each with
# config/, libs/ and start.sh, plus the sql/ directory.
FROM eclipse-temurin:25-jdk AS aion

ARG AION_DIST
COPY ${AION_DIST}/ /opt/aion/
RUN chmod +x /opt/aion/*/start.sh \
    && mkdir -p /opt/aion/game-server/data/navmesh /opt/aion/logs

FROM eclipse-temurin:25-jdk

# Runtime tools the entrypoint needs: wait for MySQL, rewrite properties.
RUN apt-get update \
    && apt-get install -y --no-install-recommends netcat-openbsd sed \
    && rm -rf /var/lib/apt/lists/*

COPY --from=gateway /out/gateway /opt/gateway/gateway
COPY --from=aion /opt/aion /opt/aion
COPY docker/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh

ENV \
    # advertised to the Aion client: its own IP or hostname
    REALM_ADDRESS=127.0.0.1 \
    # database (a "mysql" service in docker-compose.yml, or an external host)
    AION_DB_HOST=mysql \
    AION_DB_PORT=3306 \
    AION_DB_USER=aion \
    AION_DB_PASSWORD=aion \
    # shared secrets: gameserver<->login server, gameserver<->chat server
    AION_GS_PASSWORD=aion-gs \
    AION_CS_PASSWORD=aion-cs \
    # where the game server posts its events and the gateway listens
    AION_LLM_URL=http://127.0.0.1:8790/aion/events \
    AION_LLM_LISTEN=:8790 \
    # JVM heap for the game server
    AION_GAME_JAVA_OPTS="-Xms512m -Xmx2048m" \
    # run the SQL init (aion_gs.sql, aion_ls.sql, aion_cs.sql) on start
    AION_DB_INIT=1

WORKDIR /opt/aion
EXPOSE 7777 2106 10241 9014 9021 7790 8787 8789 8790

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
