FROM node:22-alpine
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev
COPY src ./src
# data/: mốc lần cuối nhận dữ liệu Binance (để lấy bù sau khi khởi động lại) - gắn volume
RUN mkdir -p data && chown node:node data
USER node
EXPOSE 3001
CMD ["node", "src/server.js"]
