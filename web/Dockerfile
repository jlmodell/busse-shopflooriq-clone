# Next.js front end. Fonts (next/font) are downloaded at BUILD time and served
# locally, so the running site needs no internet.
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
# Rewrites (/api/v1 -> Go server) are fixed at build time.
ARG SFIQ_SERVER_URL=http://server:8080
ENV SFIQ_SERVER_URL=$SFIQ_SERVER_URL NEXT_TELEMETRY_DISABLED=1
RUN npm run build

FROM node:22-alpine
WORKDIR /app
# HOSTNAME: listen on every interface (Docker sets it to the container id otherwise)
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=3000 HOSTNAME=0.0.0.0
COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static
COPY --from=build /app/public ./public
USER node
EXPOSE 3000
CMD ["node", "server.js"]
