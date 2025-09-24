# 使用官方Go镜像作为构建环境
FROM golang:1.24.5-alpine AS builder

# 设置工作目录
WORKDIR /app

# 复制go mod和sum文件
COPY go.mod go.sum ./

# 下载依赖
RUN go mod download

# 复制源代码
COPY . .

# 构建应用
RUN go build -o main cmd/cloud-storage/main.go

# 使用小型镜像作为运行环境
FROM alpine:latest

# 安装ca-certificates以支持HTTPS请求
RUN apk --no-cache add ca-certificates

# 创建工作目录
WORKDIR /root/

# 从构建环境复制二进制文件
COPY --from=builder /app/main .

# 复制配置文件
COPY --from=builder /app/configs /root/configs

# 暴露端口
EXPOSE 8080

# 设置默认配置环境
ENV CONFIG_ENV=docker

# 运行应用
CMD ["./main"]