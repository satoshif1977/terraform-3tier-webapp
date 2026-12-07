# AWS 3層 Web アーキテクチャ（Terraform）

![Terraform CI](https://github.com/satoshif1977/terraform-3tier-webapp/actions/workflows/terraform-ci.yml/badge.svg)
![Go Test](https://github.com/satoshif1977/terraform-3tier-webapp/actions/workflows/go-test.yml/badge.svg)
![Python Test](https://github.com/satoshif1977/terraform-3tier-webapp/actions/workflows/python-test.yml/badge.svg)
![TS Test](https://github.com/satoshif1977/terraform-3tier-webapp/actions/workflows/ts-test.yml/badge.svg)
[![codecov](https://codecov.io/gh/satoshif1977/terraform-3tier-webapp/graph/badge.svg)](https://codecov.io/gh/satoshif1977/terraform-3tier-webapp)
![Terraform](https://img.shields.io/badge/Terraform-623CE4?style=flat&logo=terraform&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat&logo=go&logoColor=white)
![Python](https://img.shields.io/badge/Python-3776AB?style=flat&logo=python&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-3178C6?style=flat&logo=typescript&logoColor=white)
![CloudFormation](https://img.shields.io/badge/CloudFormation-FF4F00?style=flat&logo=amazon-aws&logoColor=white)
![AWS](https://img.shields.io/badge/AWS-232F3E?style=flat&logo=amazon-aws&logoColor=white)
![Claude Code](https://img.shields.io/badge/Built%20with-Claude%20Code-orange?logo=anthropic)
![Claude Cowork](https://img.shields.io/badge/Daily%20Use-Claude%20Cowork-blueviolet?logo=anthropic)
![Claude Skills](https://img.shields.io/badge/Custom-Skills%20Configured-green?logo=anthropic)

AWS の代表的な 3層 Web アーキテクチャを Terraform で実装した学習・演習リポジトリです。
VPC・ALB・EC2・RDS・SNS/SQS を Terraform でコード化し、実際にデプロイして動作確認済みです。

> **IaC 3種比較リポジトリ**
> - **CDK 版**（TypeScript）→ [aws-cdk-3tier-app](https://github.com/satoshif1977/aws-cdk-3tier-app)
> - **CloudFormation 版**（YAML）→ [`cloudformation/template.yaml`](cloudformation/template.yaml)（同じ構成を3つのIaCツールで比較）

---

## 目的

- Terraform を使って AWS の代表的な 3層 Web アーキテクチャを構築する
- セキュリティ・可用性・コスト最適化の観点を意識した設計を実践する
- インフラ構築から運用設計までの一連の流れを習得する

---

## 想定利用シーン

| シーン | 内容 |
|--------|------|
| ポートフォリオ | 実デプロイ済みの AWS 構成として提示 |
| 運用補助業務の出発点 | 監視・障害対応 Runbook の追加土台 |
| Terraform 学習の参考 | モジュール構成・変数管理・outputs の実例 |

---

## 使用技術

| カテゴリ | 技術・サービス |
|---------|--------------|
| IaC | Terraform（モジュール構成）/ CloudFormation（比較用・[cloudformation/](cloudformation/)） |
| ネットワーク | Amazon VPC, パブリック/プライベートサブネット, NAT Gateway |
| 負荷分散 | Application Load Balancer（ALB） |
| コンピューティング | EC2（t3.micro × 2, Apache, User Data） |
| データベース | RDS MySQL 8.0（Multi-AZ, db.t3.micro） |
| メッセージング | Amazon SNS, Amazon SQS |
| セキュリティ | IAM ロール, Security Group, NACL, VPC Flow Logs, EBS 暗号化 |
| 運用 | SSM Session Manager（SSH レス接続） |
| CI | GitHub Actions（terraform fmt / validate / plan） |

---

## アーキテクチャ構成図

```
インターネット
      │
  [ALB] ─── パブリックサブネット（AZ-a / AZ-c）
      │
  ┌───┴───┐
[EC2-1]  [EC2-2] ─── プライベートサブネット（AZ-a / AZ-c）
  │    Apache  │
  └───┬───┘
      │
 [RDS MySQL Multi-AZ] ─── プライベートサブネット（AZ-a / AZ-c）
```

### Part 2：メッセージングアーキテクチャ

```
[EC2-1] ─ cron 1分ごと ─→ [SNS Topic]
                                  │
                          [SQS Queue（サブスクリプション）]
                                  │
              [EC2-2] ─ ポーリング ─→ CLI 表示
```

![アーキテクチャ構成図](docs/terraform-3tier-webapp-architecture.drawio.png)

> 編集可能ファイル: [docs/terraform-3tier-webapp-architecture.drawio](docs/terraform-3tier-webapp-architecture.drawio)

---

## デモ

ALB ラウンドロビン動作：リロードするたびにインスタンス ID・AZ（ap-northeast-1a / 1c）が切り替わる様子。

![ALB ラウンドロビン デモ](docs/demo/demo.gif)

---

## できること

### Part 1：Web サーバーの冗長構成

- ALB の DNS 名にブラウザからアクセスすると **"Hello from AWS!"** が表示される
- ページをリロードすると、表示されるインスタンス ID・AZ が切り替わる（ラウンドロビン）
- EC2 に障害が発生しても ALB のヘルスチェックが自動で切り替える

### Part 2：非同期メッセージング

- EC2-1 が 1分ごとに CPU 使用率を SNS に送信（cron）
- SQS がバッファリングし、EC2-2 がポーリングして受信・表示
- SNS → SQS のサブスクリプションで送受信を疎結合に設計

---

## 工夫した点

### セキュリティ
- **EC2 をプライベートサブネットに配置**：ALB 経由のみアクセス可能（直接公開しない）
- **IAM ロール**：アクセスキー不要。EC2 にロールをアタッチして最小権限を実現
- **二層防御**：Security Group + NACL の 2 段階フィルタリング
- **VPC Flow Logs**：全ネットワークトラフィックを CloudWatch に記録
- **ストレージ暗号化**：EC2 EBS・RDS ストレージを `encrypted = true` で保護
- **SSM Session Manager**：SSH ポート(22)不要。コンソールから安全に接続

### 可用性
- **マルチ AZ 配置**：EC2・RDS を AZ-a / AZ-c に分散配置
- **RDS Multi-AZ**：スタンバイ自動切替（フェイルオーバー約 60 秒）
- **ALB ヘルスチェック**：異常な EC2 へのトラフィックを自動停止

### Terraform 設計
- **モジュール構成**：vpc / alb / ec2 / rds / monitoring に分割して再利用可能
- **変数管理**：`variables.tf` で環境差分を吸収、`terraform.tfvars.example` で設定を明示
- **outputs**：ALB DNS・EC2 ID・RDS エンドポイントを出力して動作確認を容易に
- **CI 連携**：GitHub Actions で `fmt` / `validate` / `plan` を自動実行
- **Remote Backend**：S3（tfstate 暗号化・バージョニング）+ DynamoDB（ステートロック）でチーム開発対応

---

## Remote Backend セットアップ（S3 + DynamoDB）

tfstate を S3 で管理することで複数人での安全な共同作業が可能です。

### 構成

```
S3 バケット（tfstate 保管）
  - SSE-S3 暗号化
  - バージョニング有効（誤操作からの復旧）
  - パブリックアクセス完全ブロック

DynamoDB テーブル（ステートロック）
  - 同時実行を防止し、tfstate の破損を回避
```

### 手順

**ステップ 1：バックエンドリソースを作成（初回のみ）**

```bash
chmod +x scripts/setup-backend.sh
./scripts/setup-backend.sh webapp dev ap-northeast-1
```

**ステップ 2：`terraform/backend.tf` のバケット名を更新**

```hcl
backend "s3" {
  bucket         = "123456789012-webapp-dev-tfstate"  # 出力値に書き換え
  key            = "terraform-3tier-webapp/terraform.tfstate"
  region         = "ap-northeast-1"
  encrypt        = true
  dynamodb_table = "webapp-dev-tflock"
}
```

**ステップ 3：ローカル tfstate を S3 へ移行**

```bash
cd terraform
terraform init -migrate-state
```

---

## セキュリティ配慮

### 実装済み

| 対策 | 内容 |
|------|------|
| ネットワーク分離 | Public/Private サブネット分離。EC2・RDS はプライベートに配置 |
| 最小権限 SG | EC2 は ALB からの HTTP(80) のみ。RDS は EC2 からの MySQL(3306) のみ |
| 暗号化 | EBS・RDS ストレージを暗号化 |
| IAM ロール | アクセスキー不使用。ロールで最小権限を実現 |
| VPC Flow Logs | トラフィックログを CloudWatch に保存 |
| SSM Session Manager | SSH(22) ポートなしでコンソール接続 |

### 追加で検討すべき対策

詳細: [docs/security.md](docs/security.md)

| 優先度 | 対策 |
|--------|------|
| 高 | HTTPS 化（ACM + ALB リスナー）、CloudTrail、Secrets Manager |
| 中 | AWS WAF、GuardDuty |
| 低 | AWS Config、Security Hub |

---

## 技術的なポイント・工夫

- **Terraform モジュール構成**：vpc / alb / ec2 / rds / monitoring に分割。環境差分は `terraform.tfvars` で吸収し、モジュールを再利用できる設計
- **EC2 をプライベートサブネットに配置**：ALB 経由でのみ外部公開。直接インターネットに晒さないセキュリティ設計
- **RDS Multi-AZ フェイルオーバー**：スタンバイへの自動切替（約 60 秒）を Terraform の `multi_az = true` 1行で実現
- **SNS → SQS の非同期メッセージング**：EC2-1（送信）と EC2-2（受信）を疎結合に設計。送受信の速度差をバッファリングで吸収
- **SSM Session Manager**：SSH ポート（22）不要でコンソールから EC2 に安全接続。踏み台サーバー不要の設計
- **GitHub Actions CI**：`terraform fmt` / `validate` / `plan` を PR 時に自動実行し、コードレビュー前にインフラ差分を可視化
- **VPC Flow Logs**：全トラフィックを CloudWatch に記録。セキュリティ調査・障害対応の証跡として活用

## 今後の改善案

詳細: [docs/availability.md](docs/availability.md)

| 改善項目 | 内容 |
|---------|------|
| Auto Scaling Group | EC2 台数を負荷に応じて自動調整（最小 2 / 最大 6） |
| マルチ AZ NAT Gateway | NAT GW の単一障害点を排除 |
| CloudWatch アラーム | CPU・ALB 5xx・RDS 監視 + SNS 通知 |
| HTTPS 化 | ACM で証明書取得、ALB に HTTPS リスナー追加 |
| Secrets Manager | DB パスワードをコード管理から Secrets Manager に移行 |

---

## 構成ファイル

```
.
├── terraform/
│   ├── main.tf                    # モジュール呼び出し・全体設定
│   ├── variables.tf               # 入力変数定義
│   ├── outputs.tf                 # 出力値定義
│   ├── terraform.tfvars.example   # 設定例（コピーして使用）
│   └── modules/
│       ├── vpc/       # VPC・サブネット・NAT GW・Flow Logs
│       ├── alb/       # Application Load Balancer
│       ├── ec2/       # EC2 × 2台・IAM ロール・User Data
│       ├── rds/       # RDS MySQL Multi-AZ
│       └── monitoring/# SNS・SQS（Part 2）
├── scripts/
│   └── sqs_poller.sh  # SQS ポーリングスクリプト（Part 2 EC2-B 用）
└── docs/
    ├── architecture.drawio  # 構成図
    ├── security.md          # セキュリティ対策詳細
    ├── availability.md      # 可用性向上の追加構成
    ├── guide.md             # デプロイ実演ガイド
    └── screenshots/         # 動作確認スクリーンショット
```

---

## セットアップ手順

### 前提条件

- AWS CLI インストール・設定済み
- Terraform インストール済み（`terraform version` で確認）

### Step 1: 事前準備（5分）

```bash
git clone https://github.com/satoshif1977/terraform-3tier-webapp.git
cd terraform-3tier-webapp/terraform

cp terraform.tfvars.example terraform.tfvars
# terraform.tfvars を編集して db_password を設定
```

### Step 2: 初期化・確認（5分）

```bash
terraform init
terraform plan
# 約 42 リソースが作成予定として表示されることを確認
```

### Step 3: デプロイ（約 15〜20分）

```bash
terraform apply
# "yes" を入力して実行
# ※ RDS Multi-AZ の作成に 10〜15 分かかります
```

### Step 4: 動作確認

```bash
# ALB の DNS 名を確認してブラウザでアクセス
terraform output alb_dns_name
# http://<alb_dns_name> → "Hello from AWS!" が表示されれば成功
# リロードでインスタンス ID・AZ が切り替われば ALB ラウンドロビン動作確認 OK
```

### Step 5: 後片付け（重要）

```bash
terraform destroy
# "yes" を入力
# ⚠️ 使い終わったら必ず実行してください（放置すると課金が続きます）
```

---

## 推定コスト（東京リージョン / 1時間）

| リソース | コスト/時間 |
|---------|-----------|
| EC2 t3.micro × 2 | $0.027 |
| RDS db.t3.micro Multi-AZ | $0.040 |
| ALB | $0.024 |
| NAT Gateway | $0.062 |
| **合計** | **約 $0.15/時間（約 22円）** |

> 丸 1 日動かしても約 530 円。動作確認後は `terraform destroy` で即削除推奨。

---

## 動作確認スクリーンショット

### terraform apply 完了

![terraform apply 完了](docs/screenshots/01_terraform_apply_complete.png)

ALB・EC2・RDS・SNS・SQS を含む全リソースのデプロイ完了。

### Hello from AWS!（ALB 経由でアクセス成功）

![Hello from AWS](docs/screenshots/06_hello_from_aws.png)

ALB の DNS 名にブラウザでアクセスし、EC2 からレスポンスが返ってきた画面。

### EC2 インスタンス 2台 実行中

![EC2 インスタンス](docs/screenshots/05_ec2_instances_running.png)

AZ-a / AZ-c に 2台が正常稼働中。

### ターゲットグループ モニタリング

![ターゲットグループ](docs/screenshots/04_target_group_monitoring.png)

ALB のターゲットグループにリクエストが分散されている様子。

### RDS コンソール（利用可能・Multi-AZ 有効）

![RDS コンソール](docs/screenshots/02_rds_available.png)

![RDS 詳細](docs/screenshots/03_rds_detail_multaz.png)

db.t3.micro・Multi-AZ 有効・VPC 内プライベートサブネットに配置。

---

## トラブルシューティング

| 症状 | 原因 | 対処法 |
|---|---|---|
| `terraform apply` が途中で止まる | RDS Multi-AZ の作成に 10〜15 分かかる | 正常動作。待機する（タイムアウトではない） |
| `terraform destroy` が失敗 | `deletion_protection = true` が有効 | `terraform apply -target=module.rds` で `deletion_protection = false` に変更後 destroy |
| EC2 に SSM で接続できない | IAM ロールまたは SSM Agent が未設定 | EC2 の IAM ロールに `AmazonSSMManagedInstanceCore` ポリシーがアタッチされているか確認 |
| ALB が `502` を返す | EC2 の Apache が起動していない | SSM Session Manager で EC2 に接続し `/var/log/cloud-init-output.log` を確認 |
| Checkov が大量 FAILED | 初回実行時の想定された動作 | `soft_fail: true` → 件数確認 → コード修正 or skip → `soft_fail: false` の順で対処 |

---

## ローカル開発・テスト方法

### Terraform の静的チェック（AWS 接続不要）

```bash
cd terraform
terraform fmt -check
terraform validate
```

### Checkov ローカルスキャン

```bash
pip install checkov
checkov -d terraform/ --soft-fail
```

### terraform plan（dry-run）

```bash
cd terraform
cp terraform.tfvars.example terraform.tfvars
# terraform.tfvars を編集（db_password を設定）
aws-vault exec personal-dev-source -- terraform init
aws-vault exec personal-dev-source -- terraform plan
# 約 42 リソースが作成予定として表示されることを確認
```

### CloudFormation 版の検証（AWS 接続不要）

```bash
pip install cfn-lint
cfn-lint cloudformation/template.yaml
```

---

## CI / セキュリティスキャン

GitHub Actions で Terraform の静的解析（Checkov）を自動実行しています。

### 実施内容

| ジョブ | ワークフロー | 内容 |
|---|---|---|
| terraform fmt | terraform-ci.yml | フォーマット違反の検出 |
| terraform validate | terraform-ci.yml | 構文・参照エラーの検出 |
| terraform plan | terraform-ci.yml | 変更内容の事前確認 |
| Checkov セキュリティスキャン | terraform-ci.yml | IaC のセキュリティポリシー違反を検出（soft_fail: false） |
| Go ユニットテスト | go-test.yml | lambda_go/healthcheck 175 件・カバレッジ 92.6%（AWS 接続不要） |
| Python ユニットテスト | python-test.yml | scripts/test_validate_config.py 28 件（AWS 接続不要） |
| TypeScript 型チェック + Jest | ts-test.yml | tsc --noEmit + scripts/validate-config.test.ts 34 件 |

### セキュリティ対応（Terraform で修正した内容）

| リソース | 追加設定 |
|---|---|
| RDS | `deletion_protection = true`（誤削除防止） |

### 意図的にスキップしている項目（デモ構成の合理的な省略）

| カテゴリ | チェック対象 | 理由 |
|---|---|---|
| ALB | HTTPS 強制・TLS ポリシー・アクセスログ・削除保護・WAF | デモ構成（HTTP のみ・コスト最小化） |
| EC2 | IMDSv2・詳細モニタリング・EBS 最適化 | デモ構成 |
| RDS | 拡張モニタリング・IAM 認証・ログ出力 | デモ構成 |
| VPC / SG | NACL・デフォルト SG・egress 全許可 | yum / SSM / SNS 通信に必要 |
| SNS / SQS | KMS 暗号化 | デモ構成 |
| CloudWatch | KMS・保持期間 | デモ構成 |

> 本番化する場合は `skip_check` を順次解除し、各項目に対応する設定を追加してください。

---

## 学習で気づいたこと・躓いたポイント

### Terraform 設計

- **モジュール間の値の受け渡し**: `module.vpc.private_subnet_ids` のように outputs 経由で参照する設計に慣れるまで戸惑った。モジュール化する前に全体の依存関係を図で整理してから書くと迷いが減る。
- **`terraform destroy` が遅い**: RDS Multi-AZ は削除に 10〜15 分かかる。タイムアウトかと思ったが正常動作。事前に知っておくと焦らない。
- **`terraform plan` の読み方**: リソースが多いと差分が埋もれる。`-target=module.rds` のように特定モジュールに絞って確認する習慣をつけると効率的。

### Checkov セキュリティスキャン

- **最初は大量 FAILED が出る**: `soft_fail: true` で件数を把握 → 「本物の問題（コード修正）」と「デモ構成として意図的に省略（skip）」に分類 → `soft_fail: false` に移行、という順序が大事。
- **インラインスキップ vs グローバルスキップ**: 特定リソースだけの例外は `# checkov:skip=CKV_AWS_XXX: 理由` でコード内に直書きする。CI の `skip_check` は全リソースに波及するため多用しない。

### EC2 / User Data

- **User Data のデバッグ方法**: EC2 起動後に Apache が動かない場合、`/var/log/cloud-init-output.log` を SSM Session Manager で確認するのが最速。`cloud-init` のエラーログがそのまま出る。
- **SSM Session Manager の前提**: IAM ロール（AmazonSSMManagedInstanceCore）と SSM Agent の両方が必要。片方が欠けると接続不可。Amazon Linux 2023 は Agent がデフォルトでインストール済み。
