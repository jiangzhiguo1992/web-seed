# 构建上下文：apps/web
# docker build -f deploys/web/Dockerfile apps/web
FROM node:26-alpine AS build
WORKDIR /src
RUN corepack enable
COPY pnpm-workspace.yaml package.json pnpm-lock.yaml ./
COPY admin/package.json admin/
COPY packages ./packages
RUN pnpm install --frozen-lockfile
COPY . .
RUN pnpm -r build

FROM nginx:1.27-alpine
COPY --from=build /src/admin/dist /usr/share/nginx/html
EXPOSE 80
