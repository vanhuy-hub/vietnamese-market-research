# syntax=docker/dockerfile:1.7

FROM node:24.23.0-alpine3.24 AS dependencies

WORKDIR /app

COPY package.json package-lock.json ./

RUN npm ci


FROM dependencies AS development

COPY . .

EXPOSE 5173

CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]


FROM dependencies AS builder

ARG VITE_API_URL=""
ARG VITE_CHAT_ENGINE=""
ARG WEMAP_ACCESS_TOKEN=""

ENV VITE_API_URL=${VITE_API_URL}
ENV VITE_CHAT_ENGINE=${VITE_CHAT_ENGINE}
ENV WEMAP_ACCESS_TOKEN=${WEMAP_ACCESS_TOKEN}

COPY . .

RUN npm run build


FROM nginx:stable-alpine3.24 AS production

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /app/dist /usr/share/nginx/html

EXPOSE 80