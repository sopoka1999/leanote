# 依赖
Go 1.20.14
Mongodb 3.0.1

# 首次运行前，启动 MongoDB，并向空数据库导入初始化数据：
mongorestore --host 127.0.0.1 --port 27017 \
  --db leanote --dir ./mongodb_backup/leanote_install_data

# 修改配置（可选）
leanote/conf/app.conf

# 编译生产版本
cd /home/chenzihao/workspace/leanote
使用已下载的 Go 1.20.14
export PATH="/home/chenzihao/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.20.14.linux-amd64/bin:$PATH"
export GOTOOLCHAIN=local

go run github.com/revel/cmd/revel build \
  -a . -t ./target/leanote -m prod

# 启动编译后的程序：
bash /home/chenzihao/workspace/leanote/target/leanote/run.sh