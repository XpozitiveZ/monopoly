FROM node:24-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY index.html vite.config.js offline.mjs ./
COPY src ./src
COPY public ./public
ENV VITE_API_BASE=/api/v1
RUN npm run build && node offline.mjs

FROM alpine:3.23
COPY --from=build /app/dist /dist
CMD ["cp", "-R", "/dist/.", "/web/"]
