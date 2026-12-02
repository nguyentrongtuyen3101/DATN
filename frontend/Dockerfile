# Build: biến VITE_* (định danh công khai của app trên Entra) lấy từ .env.local lúc build
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# Chạy: nginx phục vụ file tĩnh, chuyển /api sang backend và /auth-api sang Entra (cùng origin, không cần CORS).
# File trong /etc/nginx/templates được envsubst lúc khởi động -> /etc/nginx/conf.d/default.conf;
# chỉ thay biến VITE_* (không đụng biến của nginx như $host).
FROM nginx:1.27-alpine
ENV NGINX_ENVSUBST_FILTER=^VITE_
COPY nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
