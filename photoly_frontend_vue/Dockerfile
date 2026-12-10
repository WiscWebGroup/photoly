FROM node:26-alpine AS builder

COPY . /app/
WORKDIR /app

RUN npm install -g pnpm@10.30.1 \
    && pnpm install --frozen-lockfile
# Docker serves the API through nginx on the same origin, including over LAN HTTP.
# An explicit build argument can still target a separately hosted API.
ARG VITE_APP_BASE_URL=/api
ARG PHOTOLY_REVISION=development
ARG PHOTOLY_SOURCE_URL=
ENV VITE_PHOTOLY_REVISION=$PHOTOLY_REVISION VITE_PHOTOLY_SOURCE_URL=$PHOTOLY_SOURCE_URL
RUN VITE_APP_BASE_URL="$VITE_APP_BASE_URL" pnpm run build
# Precompress text assets at the highest Brotli level; nginx serves the .br file to
# browsers that accept it (brotli_static) and compresses anything else on the fly.
# After the build, so the PWA precache manifest never lists the .br copies.
RUN apk add --no-cache brotli \
    && find dist -type f -size +1k \( -name '*.js' -o -name '*.mjs' -o -name '*.css' -o -name '*.html' \
        -o -name '*.svg' -o -name '*.json' -o -name '*.webmanifest' -o -name '*.wasm' -o -name '*.txt' \) \
        -exec brotli --best --keep {} +

# Google's ngx_brotli as dynamic modules, compiled against the exact nginx release of
# the runtime image (nginx.org packages ship no Brotli module). The commit pins the
# Brotli library too, through its submodule (v1.2.1).
FROM nginx:alpine AS brotli
ARG NGX_BROTLI_COMMIT=53e0fb55f250f48fe80c0ddbf6c0f7103cdbaae1
RUN apk add --no-cache build-base cmake git linux-headers pcre2-dev zlib-dev
WORKDIR /build
RUN git init -q ngx_brotli \
    && git -C ngx_brotli fetch -q --depth 1 https://github.com/google/ngx_brotli.git "$NGX_BROTLI_COMMIT" \
    && git -C ngx_brotli checkout -q FETCH_HEAD \
    && test "$(git -C ngx_brotli rev-parse HEAD)" = "$NGX_BROTLI_COMMIT" \
    && git -C ngx_brotli submodule update -q --init --depth 1 \
    && cmake -S ngx_brotli/deps/brotli -B ngx_brotli/deps/brotli/out -DCMAKE_BUILD_TYPE=Release \
        -DBUILD_SHARED_LIBS=OFF -DCMAKE_POSITION_INDEPENDENT_CODE=ON -DBROTLI_DISABLE_TESTS=ON \
    && cmake --build ngx_brotli/deps/brotli/out --target brotlienc -j"$(nproc)" \
    && wget -qO nginx.tar.gz "https://nginx.org/download/nginx-${NGINX_VERSION}.tar.gz" \
    && mkdir nginx && tar -xzf nginx.tar.gz -C nginx --strip-components=1 \
    && cd nginx && ./configure --with-compat --add-dynamic-module=../ngx_brotli >/dev/null \
    && make -j"$(nproc)" modules >/dev/null \
    && strip objs/ngx_http_brotli_filter_module.so objs/ngx_http_brotli_static_module.so

FROM nginx:alpine

WORKDIR /usr/share/nginx/html

RUN rm -rf ./*

COPY --from=builder /app/dist .
COPY --from=builder /app/dist/legal /usr/share/photoly/licenses/frontend
# Installed Alpine package versions, so the corresponding upstream sources can be identified.
RUN apk info -v | sort > /usr/share/photoly/licenses/system-packages.txt

COPY --from=brotli /build/nginx/objs/ngx_http_brotli_filter_module.so /build/nginx/objs/ngx_http_brotli_static_module.so /usr/lib/nginx/modules/
COPY --from=brotli /build/ngx_brotli/LICENSE /usr/share/photoly/licenses/ngx_brotli/LICENSE
COPY --from=brotli /build/ngx_brotli/deps/brotli/LICENSE /usr/share/photoly/licenses/brotli/LICENSE
# load_module belongs in the main context, which the conf.d template cannot reach.
# `nginx -t` fails the build if the modules do not match this nginx binary.
RUN { printf 'load_module modules/ngx_http_brotli_filter_module.so;\nload_module modules/ngx_http_brotli_static_module.so;\n'; \
      cat /etc/nginx/nginx.conf; } > /tmp/nginx.conf \
    && mv /tmp/nginx.conf /etc/nginx/nginx.conf \
    && nginx -t

# The stock nginx entrypoint renders templates/*.template (envsubst) into conf.d at start.
# BACKEND_UPSTREAM is host:port of the Photoly backend; override it when the service name
# `backend` is ambiguous (e.g. the web container also joins a shared proxy network).
ENV BACKEND_UPSTREAM=backend:8084
COPY ./nginx.conf /etc/nginx/templates/default.conf.template
