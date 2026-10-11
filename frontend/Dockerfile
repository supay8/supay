FROM node:24-alpine AS builder
WORKDIR /app
RUN npm install --global pnpm@11.9.0
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY frontend/package.json ./frontend/package.json
COPY packages/dashboard/package.json ./packages/dashboard/package.json
RUN pnpm install --frozen-lockfile --filter frontend...
COPY frontend ./frontend
COPY packages/dashboard ./packages/dashboard
# Same-origin proxy; never bake tenant API keys into the public bundle.
ENV VITE_API_URL=/api
RUN pnpm --filter @supay/dashboard build && pnpm --filter frontend build

FROM nginx:stable-alpine
COPY frontend/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /app/frontend/dist /usr/share/nginx/html
EXPOSE 80
