FROM node:26-alpine3.24 AS builder
WORKDIR /app

COPY front/package.json front/package-lock.json* front/pnpm-lock.yaml* front/yarn.lock* ./
RUN if [ -f pnpm-lock.yaml ]; then \
      corepack enable && pnpm install --frozen-lockfile; \
    elif [ -f yarn.lock ]; then \
      yarn install --frozen-lockfile; \
    elif [ -f package-lock.json ]; then \
      npm ci; \
    else \
      npm install; \
    fi

COPY front/ .
RUN npm run build

FROM nginx:1.31.11-alpine3.24-perl AS runner
COPY front/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /app/dist /usr/share/nginx/html

EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
