# OrcaVision Frontend

React + Vite + TypeScript, đăng nhập bằng Microsoft Entra External ID (MSAL), gọi API của `backend_core`.

## Chạy

```bash
cp .env.example .env.local   # điền giá trị Entra (định danh công khai, không phải bí mật)
npm install
npm run dev                  # http://localhost:25173 - cổng cố định, khớp redirect URI trên Entra
```

Cần `backend_core` chạy ở cổng 8080: Vite chuyển tiếp `/api` sang đó nên không cần CORS.

| Lệnh | Việc |
|---|---|
| `npm run dev` | Chạy dev server |
| `npm run build` | Kiểm tra kiểu + build production vào `dist/` |
| `npm run lint` | oxlint |
| `npm run format` | Prettier |

## Cấu trúc

```
src/
├── app/          # vỏ ứng dụng: providers, router (phân quyền theo route), layouts
├── config/       # đọc + kiểm tra biến môi trường
├── lib/          # hạ tầng dùng chung, không biết nghiệp vụ: auth (MSAL), http (apiClient), query
├── features/     # nghiệp vụ, mỗi feature: api.ts → hooks.ts → components/, xuất qua index.ts
├── pages/        # trang: chỉ ghép component của các feature
└── components/   # UI dùng chung (components/ui do shadcn sinh ra)
```

Quy tắc phụ thuộc: `pages → features → lib, components, config`.
`lib` không import `features`; feature khác chỉ import qua `index.ts`;
component không gọi `fetch` trực tiếp (luôn qua hook → api.ts → apiClient).

## Phân quyền

| Role | Ở đâu | Ghi chú |
|---|---|---|
| Guest | Không bọc gì | Chưa đăng nhập, gọi API công khai không kèm token |
| User / Admin | `<RequireRole role="...">` | Role lấy từ `GET /api/v1/me`, admin dùng được mọi chức năng của user |

Ẩn/hiện theo role ở frontend chỉ để tiện dụng; backend tự kiểm tra quyền ở từng API.
