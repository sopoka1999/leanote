# 依赖
Go 1.20.14

Mongodb 3.0.1

tips: 如果已经安装了go，使用以下命令安装特定版本的go：
```
GOTOOLCHAIN=go1.20.14 /usr/local/go/bin/go version
```
# 首次运行前，启动 MongoDB，并向空数据库导入初始化数据：
./mongodb-linux-x86_64-3.0.1/bin/mongorestore --host 127.0.0.1 --port 27017 \
  --db leanote --dir ./mongodb_backup/leanote_install_data

# 修改配置（可选）
vim leanote/conf/app.conf

# 照片及文件存放（可选）
target/leanote/src/github.com/leanote/leanote/files

# 笔记存放（可选）
位于mongodb的数据库中，数据库当前采用文件数据库，因此可以使用备份的数据或移动文件

# 编译生产版本
cd /home/chenzihao/workspace/leanote
使用已下载的 Go 1.20.14
export PATH="/home/chenzihao/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.20.14.linux-amd64/bin:$PATH"
export GOTOOLCHAIN=local

go mod download

CGO_ENABLED=0 go run github.com/revel/cmd/revel build \
  -a . -t ./target/leanote -m prod

CGO_ENABLED=0 为了编译静态版本，不再动态依赖glibc动态库，避免glibc版本不一致的问题

# 启动编译后的程序：
bash /home/chenzihao/workspace/leanote/target/leanote/run.sh

# MCP
采用HTTP MCP  server，与go 后端程序集成