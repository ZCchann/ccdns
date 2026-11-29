# ccdns 一个DNS解析器

一个分布式DNS架构

本项目运行需要3个组件，本项目为DNS控制器，解析器和网页端请点击下列跳转

[ccdns控制器](https://github.com/ZCchann/ccdns-control)

[ccdns web](https://github.com/ZCchann/ccdns-web)

## CCDNS是什么

这是源自一个被bind9的转发折腾到崩溃的菜狗运维用时1年多无数版迭代做出来的一个高性能内网DNS

采用控制器解析器分离架构，目前在内网不严谨测试中测试过每秒8.2万QPS

在做这个项目之前使用过很多产品，从bind9到mosdns。没有一个能很好的处理国内外域名分流以及企业内网域名管理

在试用完阿里融合DNS拿到报价单的那一刻，这个项目的雏形就产生了

阿里融合DNS非常好，但是自己写更有性价比

## CCDNS解析器的工作逻辑

![](docs/jpg/DNS解析流程图.png)

## 部署环境

4核8G 若clickhouse在本机部署，硬盘>=200G

部署依赖

clickhouse-server

node-exporter

## 部署教程

建议使用docker进行部署

以存储位置为/data/dns-docker/dns-resolver为例
拷贝项目中的 conf/config.json_sample 至/data/dns-docker/dns-resolver/conf 并重命名为config.json

拷贝项目中的conf/geosite.dat至/data/dns-docker/dns-resolver/conf

```
#修改config.json

{
  "debug": false,
  "local_ip": "192.168.1.1", # 本机IP地址
  "port": 5000, # API端口
  "controller_ip": "192.168.1.100", # 控制器IP
  "controller_port": "5100", # 控制器API 端口号
  "dns_records": {
    "port": "53", # DNS对外端口号
    "doh_port": "8053", # DOH对外端口
    "doh_path": "/dns-query" # DOH域名
  },
  # clickhouse 日志相关存储设置
  "clickhouse": {
    "host": "192.168.1.1",
    "port": 9000,
    "username": "dnsuser",
    "password": "dnspass123",
    "database": "dnslog"
  }
}
```

拷贝项目中的docker/docker-compose-demo.yml 至/data/dns-docker/ 并重命名为docker-compose.yml

```
x-logging: &default-logging
  driver: json-file
  options:
    max-size: "50m"
    max-file: "3"

services:
  dns-resolver:
    image: zcchann/ccnds:2.1.11
    container_name: ccdns-resolver
    restart: unless-stopped
    ports:
      - "5000:5000/tcp"
      - "53:53/udp"
      - "53:53/tcp"
      - "8053:8053/tcp"
    volumes:
      - /data/dns-docker/dns-resolver/conf:/app/conf  # 存储位置按需修改

  node-exporter:
    image: prom/node-exporter:master
    container_name: node-exporter
    restart: unless-stopped
    network_mode: host
    pid: host
    volumes:
      - /:/host:ro,rslave
      - /data/dns-docker/node-exporter/textfile:/textfile:ro  # 存储位置按需修改
    command:
      - --path.rootfs=/host
      - --collector.textfile
      - --collector.textfile.directory=/textfile
```

```
# 使用dockercompose启动
# 请注意 首次启动前需要先启动控制器，否则启动会失败
docker compose up -d
```

## 相关资料

- 📚[解析器API](./docs/api.md)
- [不严谨的测试报告](docs/压测.md)
- [docker镜像链接](https://hub.docker.com/r/zcchann/ccnds)
