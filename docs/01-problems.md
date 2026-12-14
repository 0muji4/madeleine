# 1. Web接客の業務とその問題

## 概要

専用のツールを使わずに接客する組織でも、Googleが無料で提供するツールを組み合わせれば、計測から効果の確認までの各段階を、ある程度までツールで行える。ここでいう接客（Web接客）は、組織がサイトやアプリの画面にポップアップやクーポンなどを表示し、ユーザーを購入や会員登録などの行動に導くことである（[お名前.com](https://www.onamae.com/business/article/27334/)）。

しかし、この組み合わせでは、行動データを集めるツールと接客を配信するツールが分かれ、配信するツールもWebとアプリで分かれる。この構造のため、組織は、ユーザーの直前の複数の行動を配信条件に使えず、同じユーザーへの接客をWebとアプリで1つの行動データにもとづいて扱えない。また、組織は、Webでは接客の効果を確かめる仕組みを別に用意する必要がある。

## 比較の前提

この文書では、専用のツールを使わない組織として、次の4つのツールを組み合わせて接客する組織を考える。4つのツールは、計測、配信、効果の確認の各段階を担い、いずれもGoogleが無料で提供している。専用のツールを使わない場合に組織が取りうる構成のうち、各段階をツールで行える構成として、この組み合わせを比較の相手とする。

| ツール | 担う段階 | 対象 |
| --- | --- | --- |
| Google アナリティクス 4（GA4） | 計測 | Web、アプリ |
| Google タグ マネージャー（GTM） | 接客の配信 | Web |
| Firebase In-App Messaging | 接客の配信 | iOS、Android |
| Firebase A/B Testing | 効果の確認 | iOS、Android |

## 業務の段階

この組織は、接客を次の4つの段階で進める。

1. 計測：組織は、GA4の計測タグをサイトに、GA4のSDKをアプリに組み込み、ユーザーのイベントを計測する。担当者は、GA4のレポートで集計値を確認し、ユーザーエクスプローラーで個々のユーザーの行動を時系列で確認できる（[島田, 2025](https://webtan.impress.co.jp/e/2025/11/10/50322)）。
2. 施策の立案と配信の設定：担当者は、WebではGTMでタグとトリガーを設定し、アプリではIn-App Messagingのキャンペーンでターゲットとトリガーを設定する。GTMを使うと、サイトのコードを編集せずにタグを追加・更新できる（[Google](https://developers.google.com/tag-manager?hl=ja)）。In-App Messagingでは、Firebaseコンソールでメッセージのスタイル、ターゲット、スケジュールを変更できる（[Firebase](https://firebase.google.com/docs/in-app-messaging/explore-use-cases?hl=ja)）。どちらの場合も、組織はサイトやアプリをリリースせずに接客を変えられる。
3. 接客の表示：Webでは、GTMのカスタムHTMLタグに書いたHTMLとJavaScriptでポップアップを表示する。アプリでは、In-App Messagingのテンプレート（カード、モーダル、画像のみ、バナー）で表示する。
4. 効果の確認：アプリでは、Firebase A/B Testingで、メッセージのバリアントがベースラインより効果的かどうかを判断できる（[Firebase](https://firebase.google.com/docs/ab-testing/abtest-inappmessaging?hl=ja)）。Webでは、Googleが提供していたA/BテストツールのGoogle オプティマイズが2023年9月30日に終了しており、Googleは代わりに他社のA/BテストツールとGA4の連携を提供している（[Google](https://support.google.com/analytics/answer/12979939)）。

## 各段階の問題

この組み合わせには、次の3つの問題がある。

### 問題1：配信条件に使える行動データが、直前のイベントか、処理に時間のかかる集計に限られる

In-App Messagingでは、担当者はトリガーとして、デフォルトのイベントか、Google アナリティクスで記録したイベントを指定する（[Firebase](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)）。過去の行動でユーザーを絞り込むには、担当者はGA4のオーディエンスを使う。しかし、GA4ではデータの処理に24〜48時間かかることがある（[Google](https://support.google.com/analytics/answer/11198161)）。また、GA4の開発者向けドキュメントは、オーディエンスのエクスポートではメンバーシップが1日に1回更新されると説明している（[Google](https://developers.google.com/analytics/devguides/reporting/data/v1/audience-export-expectations?hl=ja)）。In-App Messagingの絞り込みに使うオーディエンスの更新の間隔は、Firebaseのドキュメントでは確認できなかった。ただし、このオーディエンスもGA4が処理したデータにもとづく。このため、担当者は、「このセッションで商品ページを3回見たユーザー」のように、直前の複数の行動を組み合わせた条件を、ツールの設定だけでは指定できない。この条件を使うには、エンジニアがアプリのコードで行動を数え、条件を満たしたときにイベントを送る処理を施策ごとに実装し、アプリをリリースする必要がある。Webでも、GTMのトリガーはページの表示やクリックなどの条件でタグを発火させるものであり（[エックスサーバー](https://www.xserver.ne.jp/bizhp/google-tag-manager)）、ページをまたいだ行動を条件にするには、担当者が行動を記録して数えるJavaScriptを書く必要がある。

### 問題2：Webとアプリで別のツールを使うため、同じユーザーへの接客を1つの行動データで扱えない

In-App Messagingが対応するのは、iOS、Android、Flutterのアプリである（[Firebase](https://firebase.google.com/docs/in-app-messaging/?hl=ja)）。そのため、組織は、Webの接客にGTMを、アプリの接客にIn-App Messagingを使い、同じ施策を2つのツールで別々に設定する。In-App Messagingの表示頻度の上限はデバイスごとに設定されるので（[Firebase](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)）、あるユーザーがWebで接客を見たことは、アプリでの表示頻度には反映されない。また、Webでは、GTMのカスタムHTMLタグに、ポップアップの要素を作り、ページ内の位置に配置し直すJavaScriptを書く必要がある（[クラスメソッド](https://dev.classmethod.jp/articles/google-tag-manager-advertise-html-distribute/)）。そのため、同じ接客でも、Webではコードを書き、アプリではテンプレートを設定することになる。

### 問題3：Webでは、接客の効果を確かめる仕組みを別に用意する必要がある

アプリでは、Firebase A/B Testingで、接客のバリアントをベースラインと比べられる。Webでは、Google オプティマイズの終了後、Googleの無料のA/Bテストツールはなくなった（[Google](https://support.google.com/analytics/answer/12979939)）。そのため、Webで接客を表示するグループと表示しないグループを比べるには、組織は他社のツールを導入するか、ユーザーを無作為に振り分ける処理を自分で書く必要がある。前後比較で済ませると、担当者は、季節などの背景要因による変化と施策の効果を区別できず、効果を過大または過小に評価するおそれがある（[ブレインパッド, 2025](https://speakerdeck.com/brainpadpr/effect-verification-causal-inference)）。

## 結論

3つの問題は、行動データを集めるツールと接客を配信するツールが分かれていることから生じている（図1）。行動データはGA4に集まり、配信条件に使えるのは、配信するツールがその場で受け取るイベントか、GA4が時間をかけて処理した集計である（問題1）。配信するツールはWebとアプリで分かれ、同じユーザーへの接客を1つの行動データで扱えない（問題2）。効果を確かめる仕組みもアプリにしかなく、Webでは別に用意する（問題3）。

![図1 無料のツールを組み合わせた接客の構成](images/problems-1.svg)

図1 無料のツールを組み合わせた接客の構成。実線の矢印はイベントと接客の流れを、破線の矢印はGA4のオーディエンスが配信条件に使われる流れを示す。赤字と赤い破線の枠は、その箇所で起きる問題を示す。

したがって、専用のツールを使わない組織の問題は、行動データを集めるツールと接客を配信するツールが分かれ、配信するツールがWebとアプリでも分かれていることに帰着する。

## 参考文献

- お名前.com「[Web接客におけるシナリオとは｜目的や作成ポイントを解説](https://www.onamae.com/business/article/27334/)」
- 島田敬子（2025）「[GA4のユーザーエクスプローラーでN1分析! ユーザーインサイトを深く知る活用術](https://webtan.impress.co.jp/e/2025/11/10/50322)」、Web担当者Forum
- Google「[Google タグ マネージャーの概要](https://developers.google.com/tag-manager?hl=ja)」
- Google「[\[GA4\] Data freshness](https://support.google.com/analytics/answer/11198161)」
- Google「[オーディエンスのエクスポート データに関する想定](https://developers.google.com/analytics/devguides/reporting/data/v1/audience-export-expectations?hl=ja)」
- Google「[Google オプティマイズのサポート終了](https://support.google.com/analytics/answer/12979939)」
- Firebase「[Firebase In-App Messaging](https://firebase.google.com/docs/in-app-messaging/?hl=ja)」
- Firebase「[Firebase In-App Messaging でできること](https://firebase.google.com/docs/in-app-messaging/explore-use-cases?hl=ja)」
- Firebase「[キャンペーンを作成する](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)」
- Firebase「[A/B Testing を使用して In-App Messaging のテストを作成する](https://firebase.google.com/docs/ab-testing/abtest-inappmessaging?hl=ja)」
- エックスサーバー「[Googleタグマネージャーとは? できること・設定方法・使い方](https://www.xserver.ne.jp/bizhp/google-tag-manager)」
- クラスメソッド「[Google Tag Managerで広告用のHTMLタグを配信する](https://dev.classmethod.jp/articles/google-tag-manager-advertise-html-distribute/)」
- 株式会社ブレインパッド（2025）「[【新卒研修資料】効果検証\_因果推論](https://speakerdeck.com/brainpadpr/effect-verification-causal-inference)」、Speaker Deck
