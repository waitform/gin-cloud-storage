# Gin Cloud Storage

一个基于Gin框架的云存储系统，支持文件夹管理、文件上传下载和存储配额管理。

## 功能特性

- 用户文件夹管理（支持层级结构）
- 文件上传和下载
- 用户存储配额管理
- 基于用户ID的独立存储目录
- RESTful API设计

## 技术栈

- Go语言
- Gin Web框架
- GORM ORM库
- MySQL数据库
- Docker容器化部署

## 目录结构

```
gin-cloud-storage/
├── cmd/                 # 应用程序入口
├── configs/             # 配置文件
├── deployments/         # 部署文件（Docker、K8s等）
├── internal/            # 私有应用代码
│   ├── controllers/     # 控制器层
│   ├── database/        # 数据库连接管理
│   ├── models/         # 数据模型
│   ├── services/       # 业务逻辑层
│   └── utils/          # 工具类
└── uploads/            # 用户上传文件存储目录
```

## 快速开始

### 使用Docker部署

```bash
# 进入deployments目录
cd deployments

# 启动服务
docker-compose up -d

# 查看服务状态
docker-compose ps

# 停止服务
docker-compose down
```

### 本地开发

```bash
# 克隆项目
git clone <repository-url>

# 进入项目目录
cd gin-cloud-storage

# 安装依赖
go mod tidy

# 运行应用
go run cmd/cloud-storage/main.go
```

## API接口

### 文件夹相关

- `GET /api/folders/root` - 获取根目录
- `GET /api/folders/:id` - 获取指定文件夹内容
- `POST /api/folders/` - 创建新文件夹

### 文件相关

- `POST /api/files/upload` - 上传文件
- `GET /api/files/:id/download` - 下载文件

## 配置说明

配置文件位于`configs/`目录下：

```yaml
server:
  port: ":8080"           # 服务端口
  mode: "debug"           # 运行模式

database:
  type: "mysql"           # 数据库类型
  dsn: "user:pass@tcp(host:port)/dbname"  # 数据库连接字符串

storage:
  upload_path: "uploads"          # 上传文件存储路径
  default_quota: "1073741824"     # 默认存储配额（1GB）
```

## 存储管理

系统为每个用户创建独立的存储目录：
```
uploads/
└── user_{userID}/
    ├── file1.txt
    ├── image.jpg
    └── ...
```

## License

MIT