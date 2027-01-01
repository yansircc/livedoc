# 给 SQLite 做一份真正能恢复的备份

示例教程，订单数据为合成数据，命令输出为实际运行结果。2027-01-01。

> [!NOTE] 完成后你会得到
> 一份在数据库运行期间也能安全生成的备份，以及一次成功的恢复演练。关键只有一点：**用 `.backup`，不要直接 `cp` 正在使用的数据库文件。**

适合把 SQLite 用在小型服务或桌面应用里、需要自己负责备份的人。你需要会用终端，并装有 `sqlite3` 命令行工具。全程在一个新目录里操作，不会碰到已有数据。

## 为什么不能直接复制文件

开启 WAL 模式后，刚提交的数据先写进旁边的 `-wal` 文件，之后才合并回主文件。只复制主文件，就会漏掉还没合并的部分，而且不会报错。

我们做了一次对照：写入 1,000 行并提交，在合并之前分别用两种方法备份。

| 方法 | 备份里的行数 | 是否报错 |
| --- | --- | --- |
| `cp live.db copied.db` | 0 | 否 |
| `sqlite3 live.db ".backup 'b.db'"` | 1,000 | 否 |

这次实验关闭了自动合并，让问题稳定出现。平时丢多少取决于复制那一刻有多少数据尚未合并，可能一行不丢，所以这个错误很容易长期不被发现。

## 第一步：建一个练习用的数据库

```bash
mkdir sqlite-backup-demo && cd sqlite-backup-demo

sqlite3 shop.db <<'SQL'
PRAGMA journal_mode=WAL;
CREATE TABLE orders (id INTEGER PRIMARY KEY, amount INTEGER NOT NULL);
WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 1000)
INSERT INTO orders (amount) SELECT 100 + i FROM n;
SQL
```

终端显示 `wal`，表示 WAL 模式已开启。

## 第二步：备份

```bash
sqlite3 shop.db ".backup 'shop-backup.db'"
```

成功时没有输出。执行期间其他程序可以继续读写；如果写入非常频繁，备份可能反复重来，应避开高峰。

## 第三步：检查备份

```bash
sqlite3 shop-backup.db "PRAGMA integrity_check;"
sqlite3 shop.db        "SELECT count(*), sum(amount) FROM orders;"
sqlite3 shop-backup.db "SELECT count(*), sum(amount) FROM orders;"
```

应依次看到：

```text
ok
1000|600500
1000|600500
```

`ok` 只说明文件结构完整，不说明数据齐全，所以还要比较行数和合计。真实数据库在备份后可能又有新写入，两边不完全相等是正常的；这时改为比较某个时间点之前的记录。

## 第四步：演练恢复

先模拟误删，再把损坏的文件移走留存，最后恢复。

```bash
sqlite3 shop.db "DELETE FROM orders WHERE id > 400;"
sqlite3 shop.db "SELECT count(*) FROM orders;"        # 400

mkdir damaged && mv shop.db* damaged/
sqlite3 shop.db ".restore 'shop-backup.db'"
sqlite3 shop.db "SELECT count(*), sum(amount) FROM orders;"  # 1000|600500
```

> [!CAUTION] 在真实环境恢复前，先停掉使用数据库的程序
> 程序还开着旧文件时，它的写入会落到已经移走的文件里。另外要把 `shop.db`、`shop.db-wal`、`shop.db-shm` 一起移走，旧的 `-wal` 配上新的主文件可能损坏数据。

## 遇到问题时

<details>
<summary>提示 database is locked</summary>

另一个程序正持有锁。先运行 `sqlite3 shop.db ".timeout 5000" ".backup 'shop-backup.db'"`，最多等待 5 秒；仍然失败就找出长时间未提交的事务。

</details>

<details>
<summary>备份成功，但里面是空的</summary>

检查源文件名。`sqlite3` 遇到不存在的文件名时不会报错，会当作一个新的空数据库处理。

</details>

<details>
<summary>备份放在同一块硬盘上可以吗？</summary>

能应对误删，不能应对硬盘损坏或设备丢失。检查通过后，把 `shop-backup.db` 再复制到另一台设备。备份文件没有程序在写，此时可以直接复制。

</details>

## 适用范围

以上命令和输出在 macOS、`sqlite3` 3.54.0 上实际运行得到。Linux 上的命令相同，但我们没有逐一验证。数据库达到数十 GB，或者需要恢复到任意时间点时，这个方法不合适，应改用持续归档类工具。

<details>
<summary>清理练习文件</summary>

```bash
cd .. && rm -r sqlite-backup-demo
```

</details>
