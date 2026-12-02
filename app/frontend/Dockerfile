# Prod image (dev: Dockerfile.dev). A config var API_URL replaces the backend URL (no slash at the end).
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:1.29-alpine
ENV PORT=8080 API_URL=https://workflow-worker-e473ab1e.ap-localhost-1.localhost
# the image fills ${PORT} and ${API_URL} in at start
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
