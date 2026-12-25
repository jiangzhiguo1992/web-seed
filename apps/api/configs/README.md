# apps/api/configs

project-layout 的 `/configs` 目录位置：配置模板或默认配置。

本项目的配置同样只有一份真相源：默认值/边界登记在 `contracts/plug/configs.yaml`，随环境变化的部署配置登记在 `contracts/plug/env.yaml`；生成的 `env.example` 固定落在 `apps/build/contracts/`（被 gitignore）。运行时配置只从环境变量加载（12-factor），这里不复制任何 `.env` 或 YAML 模板，避免与契约漂移。
