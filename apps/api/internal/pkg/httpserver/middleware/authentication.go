package middleware

// authentication：解析并验证 Authorization Bearer JWT，注入 accountID/accessToken；缺失、无效或过期统一 401。
