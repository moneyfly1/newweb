<template>
  <!-- admin-page-shell：后台通用手机样式层的挂载点（隐藏 .page-header、卡片圆角/内边距、
       吸顶工具条等规则都以 .admin-page-shell 为前缀）。系统设置此前是唯一没挂这个类的
       后台页，导致 admin-mobile.css 的一批手机规则对它不生效、本页只能再写一套覆盖。 -->
  <div class="admin-page-shell settings-page">
    <!-- 统一的页面头部（手机端由 .admin-page-shell > .page-header 全局隐藏，保存走右下 FAB） -->
    <div class="page-header">
      <div class="header-left">
        <h2 class="page-title">系统设置</h2>
        <p class="page-subtitle">配置站点的核心运行参数、支付接口及安全策略</p>
      </div>
      <div class="header-right">
        <n-button type="primary" :loading="saving" @click="handleSave">
          <template #icon><n-icon><save-outline /></n-icon></template>
          保存所有更改
        </n-button>
      </div>
    </div>

    <!-- 手机端吸顶标题（page-header 被隐藏后仍能看出当前页面；保存用右下角悬浮按钮） -->
    <div v-if="appStore.isMobile" class="mobile-toolbar app-sticky-toolbar">
      <div class="mobile-toolbar-title">系统设置</div>
    </div>

    <!-- 设置容器：仿应用级布局 -->
    <n-card :bordered="false" content-style="padding: 0;" class="settings-card">
      <div class="settings-layout">
        <!-- 左侧导航区 -->
        <div class="settings-sidebar">
          <div 
            v-for="item in menuOptions" 
            :key="item.key"
            :class="['sidebar-item', activeTab === item.key ? 'active' : '']"
            @click="activeTab = item.key"
          >
            <n-icon :component="item.icon" size="20" />
            <span class="item-label">{{ item.label }}</span>
          </div>
        </div>

        <!-- 右侧内容区 -->
        <div class="settings-content">
          <n-spin :show="loading">
            <div class="content-inner">
              <transition name="fade-slide" mode="out-in">
                <!-- 基础设置 -->
                <div v-if="activeTab === 'basic'" key="basic">
                  <n-h3 prefix="bar">站点信息</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="站点名称"><n-input v-model:value="form.site_name" placeholder="网站显示的名称" /></n-form-item-gi>
                    <n-form-item-gi label="站点地址"><n-input v-model:value="form.site_url" placeholder="https://your-domain.com" /></n-form-item-gi>
                    <n-form-item-gi label="站点描述" span="2"><n-input v-model:value="form.site_description" type="textarea" :rows="2" /></n-form-item-gi>
                    <n-form-item-gi label="站点图标" span="2">
                      <n-upload
                        :max="1"
                        accept="image/png,image/jpeg,image/svg+xml,image/x-icon"
                        :default-upload="false"
                        @change="handleIconUpload"
                      >
                        <n-button>上传图标</n-button>
                      </n-upload>
                      <n-text depth="3" style="margin-left: 12px; font-size: 12px">
                        支持 PNG、JPG、SVG、ICO 格式，建议尺寸 32x32 或 64x64
                      </n-text>
                      <div v-if="form.site_icon" style="margin-top: 8px">
                        <img :src="form.site_icon" style="width: 32px; height: 32px" alt="站点图标" />
                      </div>
                    </n-form-item-gi>
                  </n-grid>
                  <n-divider />
                  <n-h3 prefix="bar">注册与访问</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32" :y-gap="16">
                    <n-form-item-gi label="开放用户注册"><n-switch v-model:value="form.register_enabled" /></n-form-item-gi>
                    <n-form-item-gi label="强制邀请码注册"><n-switch v-model:value="form.register_invite_required" /></n-form-item-gi>
                    <n-form-item-gi label="开启邮箱验证 (OTP)"><n-switch v-model:value="form.register_email_verify" /></n-form-item-gi>
                    <n-form-item-gi label="Telegram 快捷登录"><n-switch v-model:value="form.telegram_login_enabled" /></n-form-item-gi>
                  </n-grid>
                </div>

                <!-- 运营设置 -->
                <div v-else-if="activeTab === 'operation'" key="operation">
                  <n-h3 prefix="bar">新用户激励</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="初始订阅天数"><n-input-number v-model:value="form.default_subscribe_days" style="width:100%" /></n-form-item-gi>
                    <n-form-item-gi label="默认设备限制"><n-input-number v-model:value="form.default_device_limit" style="width:100%" /></n-form-item-gi>
                    <n-form-item-gi label="邀请人奖励 (元)"><n-input-number v-model:value="form.invite_default_inviter_reward" :precision="2" style="width:100%" /></n-form-item-gi>
                    <n-form-item-gi label="受邀人奖励 (元)"><n-input-number v-model:value="form.invite_default_invitee_reward" :precision="2" style="width:100%" /></n-form-item-gi>
                  </n-grid>
                  <n-divider />
                  <n-h3 prefix="bar">每日签到</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 3" :x-gap="24">
                    <n-form-item-gi label="启用签到"><n-switch v-model:value="form.checkin_enabled" /></n-form-item-gi>
                    <n-form-item-gi label="最小奖励 (分)"><n-input-number v-model:value="form.checkin_min_reward" style="width:100%" /></n-form-item-gi>
                    <n-form-item-gi label="最大奖励 (分)"><n-input-number v-model:value="form.checkin_max_reward" style="width:100%" /></n-form-item-gi>
                  </n-grid>
                </div>

                <!-- 支付设置 -->
                <div v-else-if="activeTab === 'payment'" key="payment">
                  <n-alert type="warning" style="margin-bottom: 24px;">敏感密钥在保存时若未修改（显示为 ****）将不会被覆盖。</n-alert>
                  <n-collapse arrow-placement="right" :default-expanded-names="[]">
                    <n-collapse-item title="支付宝 (Alipay)" name="alipay">
                      <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                        <n-form-item-gi label="启用状态"><n-switch v-model:value="form.pay_alipay_enabled" /></n-form-item-gi>
                        <n-form-item-gi label="沙箱模式"><n-switch v-model:value="form.pay_alipay_sandbox" /></n-form-item-gi>
                        <n-form-item-gi label="应用 AppID"><n-input v-model:value="form.pay_alipay_app_id" /></n-form-item-gi>
                        <n-form-item-gi label="支付公网域名"><n-input v-model:value="form.payment_public_base_url" placeholder="https://某站点" /></n-form-item-gi>
                        <n-form-item-gi label="应用私钥" span="2"><n-input v-model:value="form.pay_alipay_private_key" type="textarea" :rows="3" /></n-form-item-gi>
                        <n-form-item-gi label="支付宝公钥" span="2"><n-input v-model:value="form.pay_alipay_public_key" type="textarea" :rows="3" /></n-form-item-gi>
                        <n-form-item-gi label="异步通知地址" span="2"><n-input v-model:value="form.pay_alipay_notify_url" placeholder="留空则使用支付公网域名自动生成 /api/v1/payment/notify/alipay" /></n-form-item-gi>
                        <n-form-item-gi label="同步返回地址" span="2"><n-input v-model:value="form.pay_alipay_return_url" placeholder="留空则使用支付公网域名自动生成 /api/v1/payment/success" /></n-form-item-gi>
                      </n-grid>
                    </n-collapse-item>
                    <n-collapse-item title="码支付 (CodePay)" name="codepay">
                      <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                        <n-form-item-gi label="启用状态"><n-switch v-model:value="form.pay_codepay_enabled" /></n-form-item-gi>
                        <n-form-item-gi label="网关地址" span="2"><n-input v-model:value="form.pay_codepay_gateway" placeholder="https://mzf.akwl.net" /><template #feedback>填写官网地址，系统自动拼接 API 路径</template></n-form-item-gi>
                        <n-form-item-gi label="商户ID"><n-input v-model:value="form.pay_codepay_merchant_id" /></n-form-item-gi>
                        <n-form-item-gi label="商户密钥"><n-input v-model:value="form.pay_codepay_secret_key" type="password" show-password-on="click" /></n-form-item-gi>
                        <n-form-item-gi label="回调与返回地址" span="2">
                          <n-text depth="3">
                            无需填写：系统按「支付公网域名」自动生成异步通知
                            <code>/api/v1/payment/notify/codepay</code> 与同步返回
                            <code>/api/v1/payment/success</code>（如需覆盖，仅支持后台配置接口）
                          </n-text>
                        </n-form-item-gi>
                        <n-form-item-gi label="启用支付宝"><n-switch v-model:value="form.pay_codepay_alipay_enabled" /></n-form-item-gi>
                        <n-form-item-gi label="启用微信支付"><n-switch v-model:value="form.pay_codepay_wxpay_enabled" /></n-form-item-gi>
                      </n-grid>
                    </n-collapse-item>
                    <n-collapse-item title="易支付 (Epay)" name="epay">
                      <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                        <n-form-item-gi label="启用状态"><n-switch v-model:value="form.pay_epay_enabled" /></n-form-item-gi>
                        <n-form-item-gi label="网关地址" span="2"><n-input v-model:value="form.pay_epay_gateway" placeholder="https://mzf.akwl.net/xpay/epay" /></n-form-item-gi>
                        <n-form-item-gi label="商户号"><n-input v-model:value="form.pay_epay_merchant_id" /></n-form-item-gi>
                        <n-form-item-gi label="商户密钥"><n-input v-model:value="form.pay_epay_secret_key" type="password" show-password-on="click" /></n-form-item-gi>
                      </n-grid>
                    </n-collapse-item>
                    <n-collapse-item title="Stripe (信用卡)" name="stripe">
                      <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                        <n-form-item-gi label="启用状态"><n-switch v-model:value="form.pay_stripe_enabled" /></n-form-item-gi>
                        <n-form-item-gi label="汇率 (1 USD = ? CNY)"><n-input-number v-model:value="form.pay_stripe_exchange_rate" :precision="2" style="width:100%" /></n-form-item-gi>
                        <n-form-item-gi label="Publishable Key" span="2"><n-input v-model:value="form.pay_stripe_publishable_key" /></n-form-item-gi>
                        <n-form-item-gi label="Secret Key" span="2"><n-input v-model:value="form.pay_stripe_secret_key" type="password" show-password-on="click" /></n-form-item-gi>
                        <n-form-item-gi label="Webhook Secret" span="2"><n-input v-model:value="form.pay_stripe_webhook_secret" type="password" show-password-on="click" /></n-form-item-gi>
                      </n-grid>
                    </n-collapse-item>
                    <n-collapse-item title="内部余额支付" name="balance">
                      <n-form-item label="允许使用余额购买套餐"><n-switch v-model:value="form.pay_balance_enabled" /></n-form-item>
                    </n-collapse-item>
                  </n-collapse>
                </div>

                <!-- 邮件设置 -->
                <div v-else-if="activeTab === 'email'" key="email">
                  <n-h3 prefix="bar">SMTP 发信服务器</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="SMTP 主机"><n-input v-model:value="form.smtp_host" /></n-form-item-gi>
                    <n-form-item-gi label="端口"><n-input-number v-model:value="form.smtp_port" style="width:100%" /></n-form-item-gi>
                    <n-form-item-gi label="用户名"><n-input v-model:value="form.smtp_username" /></n-form-item-gi>
                    <n-form-item-gi label="密码"><n-input v-model:value="form.smtp_password" type="password" show-password-on="click" /></n-form-item-gi>
                    <n-form-item-gi label="加密方式"><n-select v-model:value="form.smtp_encryption" :options="encryptionOptions" /></n-form-item-gi>
                    <n-form-item-gi label="发件人地址"><n-input v-model:value="form.smtp_from_email" /></n-form-item-gi>
                  </n-grid>
                  <n-divider />
                  <n-h3 prefix="bar">连接测试</n-h3>
                  <n-input-group style="max-width: 400px;">
                    <n-input v-model:value="testEmail" placeholder="接收测试邮件的邮箱" />
                    <n-button type="info" :loading="sendingTest" @click="handleSendTestEmail">发送测试</n-button>
                  </n-input-group>
                </div>

                <!-- 通知设置 -->
                <div v-else-if="activeTab === 'notify'" key="notify">
                  <n-h3 prefix="bar">邮件通知</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="启用通知"><n-switch v-model:value="form.notify_email_enabled" /></n-form-item-gi>
                    <n-form-item-gi label="管理员邮箱"><n-input v-model:value="form.notify_admin_email" placeholder="admin@example.com" /></n-form-item-gi>
                  </n-grid>
                  <n-divider />
                  <n-h3 prefix="bar">Telegram 机器人通知</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="启用通知"><n-switch v-model:value="form.notify_telegram_enabled" /></n-form-item-gi>
                    <n-form-item-gi label="管理员 ChatID"><n-input v-model:value="form.notify_telegram_chat_id" /></n-form-item-gi>
                    <n-form-item-gi label="Bot Token" span="2"><n-input v-model:value="form.notify_telegram_bot_token" type="password" show-password-on="click" /></n-form-item-gi>
                  </n-grid>
                  <n-divider />
                  <n-h3 prefix="bar">Bark 推送通知</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="启用通知"><n-switch v-model:value="form.notify_bark_enabled" /></n-form-item-gi>
                    <n-form-item-gi label="Device Key"><n-input v-model:value="form.notify_bark_device_key" placeholder="设备密钥" /></n-form-item-gi>
                    <n-form-item-gi label="服务器地址" span="2"><n-input v-model:value="form.notify_bark_server" placeholder="https://api.day.app" /></n-form-item-gi>
                  </n-grid>
                  <n-button type="info" :loading="testingBark" @click="handleTestBark" style="margin-top: 12px;">发送测试</n-button>
                  <n-divider />
                  <n-h3 prefix="bar">管理员订阅事件</n-h3>
                  <n-text depth="3" style="display: block; margin-bottom: 16px; font-size: 13px;">
                    控制是否向管理员发送通知（邮件/Telegram/Bark）
                  </n-text>
                  <n-grid :cols="appStore.isMobile ? 2 : 3" :x-gap="24" :y-gap="12">
                    <n-form-item-gi label="新用户注册"><n-switch v-model:value="form.notify_new_user" /></n-form-item-gi>
                    <n-form-item-gi label="新订单创建"><n-switch v-model:value="form.notify_new_order" /></n-form-item-gi>
                    <n-form-item-gi label="支付成功"><n-switch v-model:value="form.notify_payment_success" /></n-form-item-gi>
                    <n-form-item-gi label="充值成功"><n-switch v-model:value="form.notify_recharge_success" /></n-form-item-gi>
                    <n-form-item-gi label="新工单提醒"><n-switch v-model:value="form.notify_new_ticket" /></n-form-item-gi>
                    <n-form-item-gi label="订阅重置"><n-switch v-model:value="form.notify_subscription_reset" /></n-form-item-gi>
                    <n-form-item-gi label="异常登录"><n-switch v-model:value="form.notify_abnormal_login" /></n-form-item-gi>
                    <n-form-item-gi label="未支付订单"><n-switch v-model:value="form.notify_unpaid_order" /></n-form-item-gi>
                    <n-form-item-gi label="到期提醒"><n-switch v-model:value="form.notify_expiry_reminder" /></n-form-item-gi>
                  </n-grid>
                  <n-divider />
                  <n-h3 prefix="bar">用户通知开关</n-h3>
                  <n-text depth="3" style="display: block; margin-bottom: 16px; font-size: 13px;">
                    控制是否向用户发送邮件通知（用户可在个人设置中进一步控制）
                  </n-text>
                  <n-grid :cols="appStore.isMobile ? 2 : 3" :x-gap="24" :y-gap="12">
                    <n-form-item-gi label="欢迎邮件"><n-switch v-model:value="form.user_notify_welcome" /></n-form-item-gi>
                    <n-form-item-gi label="支付成功"><n-switch v-model:value="form.user_notify_payment" /></n-form-item-gi>
                    <n-form-item-gi label="到期提醒"><n-switch v-model:value="form.user_notify_expiry" /></n-form-item-gi>
                    <n-form-item-gi label="已过期通知"><n-switch v-model:value="form.user_notify_expired" /></n-form-item-gi>
                    <n-form-item-gi label="订阅重置"><n-switch v-model:value="form.user_notify_reset" /></n-form-item-gi>
                    <n-form-item-gi label="账户状态变更"><n-switch v-model:value="form.user_notify_account_status" /></n-form-item-gi>
                    <n-form-item-gi label="未支付订单"><n-switch v-model:value="form.user_notify_unpaid_order" /></n-form-item-gi>
                  </n-grid>
                </div>

                <!-- 域名设置：站点域名 / 订阅专用域名 / 备用域名 + 一键应用并体检 -->
                <div v-else-if="activeTab === 'domain'" key="domain">
                  <n-h3 prefix="bar">域名分工</n-h3>
                  <n-alert type="info" :show-icon="true" style="margin-bottom: 14px">
                    订阅接口只校验 token、不校验域名，所以<b>同一 token 在任意绑定到本机的域名下都能用</b>：
                    换域名不需要迁移数据，客户也不用更换 token。
                    这里设置只影响<b>新生成的订阅地址</b>，老域名地址继续有效。
                  </n-alert>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="站点域名（打开网站用）">
                      <n-input v-model:value="domainForm.site_url" placeholder="https://某站点" />
                    </n-form-item-gi>
                    <n-form-item-gi label="订阅专用域名（优先生成订阅地址）">
                      <n-input v-model:value="domainForm.subscription_domain" placeholder="https://某站点" />
                    </n-form-item-gi>
                    <n-form-item-gi label="备用站点域名" span="2">
                      <n-input v-model:value="domainForm.backup_site_url" placeholder="https://某站点（网站打不开时的备用入口）" />
                    </n-form-item-gi>
                    <n-form-item-gi label="备用订阅域名（逗号分隔，可填多个）" span="2">
                      <n-input
                        v-model:value="domainForm.mirrorsText"
                        type="textarea"
                        :rows="2"
                        placeholder="https://某站点,https://某站点"
                      />
                      <template #feedback>这些域名会与主订阅地址一起展示给客户，主域名被屏蔽时可一键切换</template>
                    </n-form-item-gi>
                  </n-grid>

                  <n-space align="center" style="margin-top: 8px">
                    <n-button type="primary" :loading="applyingDomain" @click="handleApplyDomain">
                      一键应用并体检
                    </n-button>
                    <n-button secondary :loading="checkingDomain" @click="loadDomainSettings">刷新体检结果</n-button>
                    <span v-if="domainResult?.message" class="domain-msg">{{ domainResult.message }}</span>
                  </n-space>

                  <n-divider>体检结果</n-divider>
                  <!-- 手机端：7 列语义表无滚动能力，包一层 .table-scroll（styles/mobile-app-ui.css） -->
                  <div v-if="domainChecks.length" class="table-scroll">
                  <n-table :bordered="false" size="small">
                    <thead>
                      <tr>
                        <th>域名</th>
                        <th>用途</th>
                        <th>解析</th>
                        <th>HTTPS/证书</th>
                        <th>接口</th>
                        <th>证书剩余</th>
                        <th>问题</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="chk in domainChecks" :key="chk.domain">
                        <td>{{ chk.domain }}</td>
                        <td>{{ chk.role }}</td>
                        <td><n-tag size="tiny" :type="chk.dns_ok ? 'success' : 'error'">{{ chk.dns_ok ? '正常' : '失败' }}</n-tag></td>
                        <td><n-tag size="tiny" :type="chk.https_ok && chk.cert_ok ? 'success' : 'error'">{{ chk.https_ok && chk.cert_ok ? '正常' : '异常' }}</n-tag></td>
                        <td><n-tag size="tiny" :type="chk.api_reachable ? 'success' : 'error'">{{ chk.api_reachable ? '200' : '异常' }}</n-tag></td>
                        <td>
                          <span v-if="chk.cert_days_left">{{ chk.cert_days_left }} 天</span>
                          <span v-else>-</span>
                        </td>
                        <td class="domain-problems">
                          <span v-if="!chk.problems || !chk.problems.length">-</span>
                          <div v-for="(pb, i) in chk.problems || []" :key="i">· {{ pb }}</div>
                        </td>
                      </tr>
                    </tbody>
                  </n-table>
                  </div>
                  <n-empty v-else description="点「一键应用并体检」后显示结果" size="small" />

                  <n-alert type="warning" :show-icon="true" style="margin-top: 14px">
                    支付回调地址不受这里影响（仍按 <code>pay_*_notify_url</code> / <code>payment_public_base_url</code> 走），
                    换域名不会导致支付回调失效。
                  </n-alert>
                  <n-alert type="default" :show-icon="true" style="margin-top: 10px">
                    短订阅地址（路径特征更中性，被封时更耐扛）：<code>https://你的域名/api/v1/s/&lt;token&gt;</code>
                  </n-alert>
                </div>

                <!-- 安全设置 -->
                <div v-else-if="activeTab === 'security'" key="security">
                  <n-h3 prefix="bar">后台安全控制</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="最大登录失败次数">
                      <n-input-number v-model:value="form.max_login_attempts" style="width:100%" />
                      <template #feedback>同一账号在同一 IP 上失败达到该次数即锁定；填 0 表示不锁定</template>
                    </n-form-item-gi>
                    <n-form-item-gi label="锁定时长 (分钟)">
                      <n-input-number v-model:value="form.login_lockout_minutes" style="width:100%" />
                      <template #feedback>填 0 表示不锁定；客户被锁后可在「用户管理 → 登录限制 / 解封」里立即解除</template>
                    </n-form-item-gi>
                    <n-form-item-gi label="管理后台 IP 白名单" span="2">
                      <n-input v-model:value="form.ip_whitelist" type="textarea" :rows="3" placeholder="每行一个 IP 地址，留空则不限制" />
                    </n-form-item-gi>
                  </n-grid>
                  <n-divider />
                  <n-h3 prefix="bar">日志清理</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="日志保留天数">
                      <n-input-number v-model:value="form.log_retention_days" :min="1" :max="3650" style="width:100%" />
                      <template #feedback>超过此天数的日志将在每日自动清理任务中被删除</template>
                    </n-form-item-gi>
                  </n-grid>
                  <n-button type="warning" :loading="cleaningLogs" @click="handleCleanOldLogs" style="margin-top: 8px;">
                    立即清理旧日志
                  </n-button>
                  <n-divider />
                  <n-h3 prefix="bar">数据维护 · IP 地区库</n-h3>
                  <n-space align="center">
                    <n-button secondary :loading="geoIPUpdating" :disabled="geoIPUpdating" @click="handleUpdateGeoIP">
                      {{ geoIPUpdating ? '正在后台更新…' : '更新 GeoIP 数据库' }}
                    </n-button>
                    <n-button secondary :loading="backfilling" @click="handleBackfillLocations">回填历史地区</n-button>
                    <n-button secondary :loading="recomputing" @click="handleRecomputeLocations">重算全部地区</n-button>
                  </n-space>
                  <n-alert v-if="geoIPMessage" :type="geoIPHasFailure ? 'warning' : 'info'" style="margin-top: 10px;" :show-icon="true">
                    {{ geoIPMessage }}
                    <div v-if="geoIPResults.length" style="margin-top: 6px; font-size: 12px; line-height: 1.7;">
                      <div v-for="r in geoIPResults" :key="r.file">
                        {{ r.ok ? '✅' : '❌' }} {{ r.file }}
                        <span v-if="r.ok"> · {{ (r.size / 1024 / 1024).toFixed(1) }} MB</span>
                        <span v-else-if="r.error"> · {{ r.error }}</span>
                      </div>
                    </div>
                  </n-alert>
                </div>

                <!-- 备份恢复 -->
                <div v-else-if="activeTab === 'backup'" key="backup">
                  <n-h3 prefix="bar">数据备份</n-h3>
                  <n-space style="margin-bottom: 20px;">
                    <n-button type="primary" :loading="backupCreating" @click="handleCreateBackup">创建数据库备份</n-button>
                  </n-space>

                  <n-h3 prefix="bar">GitHub 远程备份</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="启用 GitHub 备份"><n-switch v-model:value="form.backup_github_enabled" /></n-form-item-gi>
                    <n-form-item-gi label="仓库地址"><n-input v-model:value="form.backup_github_repo" placeholder="owner/repo" /></n-form-item-gi>
                    <n-form-item-gi label="GitHub Token" span="2"><n-input v-model:value="form.backup_github_token" type="password" show-password-on="click" placeholder="ghp_xxxxxxxxxxxx" /></n-form-item-gi>
                  </n-grid>
                  <n-divider />

                  <n-h3 prefix="bar">定时自动备份</n-h3>
                  <n-text depth="3" style="display: block; margin-bottom: 16px; font-size: 13px;">
                    开启后系统将在每天指定时间自动创建数据库备份，备份文件按年月归档存放（如 backups/2026/05/）
                  </n-text>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="启用定时备份"><n-switch v-model:value="form.backup_auto_enabled" /></n-form-item-gi>
                    <n-form-item-gi label="每日备份时间">
                      <n-time-picker v-model:formatted-value="form.backup_auto_time" format="HH:mm" :disabled="!form.backup_auto_enabled" style="width: 100%" />
                    </n-form-item-gi>
                  </n-grid>
                  <n-divider />

                  <n-h3 prefix="bar">备份恢复</n-h3>
                  <n-alert type="warning" style="margin-bottom: 16px;">
                    恢复操作会用备份文件替换当前数据库。系统会在恢复前自动创建安全备份，但请谨慎操作。
                  </n-alert>
                  <n-space vertical :size="16">
                    <n-radio-group :value="restoreSource" @update:value="handleSwitchSource">
                      <n-radio-button value="local">本地备份</n-radio-button>
                      <n-radio-button value="github" :disabled="!form.backup_github_enabled">GitHub 备份</n-radio-button>
                    </n-radio-group>
                    <n-alert v-if="restoreSource === 'github' && !form.backup_github_enabled" type="info">
                      请先在上方启用并配置 GitHub 远程备份后使用此功能。
                    </n-alert>
                    <n-space align="center" v-if="restoreSource !== 'github' || form.backup_github_enabled">
                      <n-select v-model:value="filterYear" :options="availableYears" placeholder="选择年份" clearable style="width: 130px" @update:value="filterMonth = null" />
                      <n-select v-model:value="filterMonth" :options="availableMonths" placeholder="选择月份" clearable style="width: 130px" />
                      <n-button quaternary size="small" @click="handleRefreshList">
                        <template #icon><n-icon><refresh-outline /></n-icon></template>
                        刷新
                      </n-button>
                      <n-text depth="3" style="font-size: 13px;">
                        共 {{ filteredBackupList.length }} 个备份文件
                      </n-text>
                    </n-space>
                    <n-spin :show="backupListLoading || githubBackupListLoading" v-if="restoreSource !== 'github' || form.backup_github_enabled">
                      <!-- 手机端：包 .table-scroll 横向滚动，避免 5 列把卡片撑破 -->
                      <div class="table-scroll" v-if="filteredBackupList.length > 0">
                      <n-table :bordered="false" :single-line="false" size="small">
                        <thead>
                          <tr>
                            <th>文件名</th>
                            <th>归档目录</th>
                            <th>大小</th>
                            <th v-if="restoreSource === 'local'">备份时间</th>
                            <th style="width: 100px">操作</th>
                          </tr>
                        </thead>
                        <tbody>
                          <tr v-for="item in pagedBackupList" :key="item.rel_path">
                            <td>{{ item.name || item.filename }}</td>
                            <td><n-tag size="small" :bordered="false" :type="restoreSource === 'github' ? 'success' : 'info'">{{ item.folder }}</n-tag></td>
                            <td>{{ formatSize(item.size) }}</td>
                            <td v-if="restoreSource === 'local'">{{ formatDateTime(item.created_at) }}</td>
                            <td>
                              <n-button size="small" type="warning" :loading="restoringPath === item.rel_path" :disabled="restoringPath !== '' && restoringPath !== item.rel_path" @click="handleRestore(item)">
                                恢复
                              </n-button>
                            </td>
                          </tr>
                        </tbody>
                      </n-table>
                      </div>
                      <n-empty v-else description="当前筛选条件下暂无备份文件" style="padding: 40px 0" />
                      <list-pagination
                        v-if="filteredBackupList.length > backupPageSize"
                        v-model:page="backupPage"
                        :page-size="backupPageSize"
                        :item-count="filteredBackupList.length"
                        :page-sizes="[10, 20, 50, 100]"
                        :show-size-picker="true"
                        @update:page="backupPage = $event"
                        @update:page-size="(ps: number) => { backupPageSize = ps; backupPage = 1 }"
                      />
                    </n-spin>
                  </n-space>
                </div>

                <!-- GitHub 节点同步 -->
                <div v-else-if="activeTab === 'github_nodes'" key="github_nodes">
                  <n-alert type="info" style="margin-bottom: 24px;">
                    定期从 GitHub 私有仓库把文件<b>原样下载</b>到服务器 uploads/nodes 目录，公开外链地址为
                    <n-text strong>{{ nodesBaseUrl }}文件名</n-text>
                    。此功能<b>只下载文件，不会导入或修改节点管理</b>，你可以自行使用外链地址。
                    Token 需要拥有仓库读取（repo）权限，仅保存在服务器数据库中，公开链接不会泄露 Token。
                  </n-alert>

                  <n-h3 prefix="bar">同步配置</n-h3>
                  <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                    <n-form-item-gi label="启用定时同步"><n-switch v-model:value="form.gh_nodes_enabled" /></n-form-item-gi>
                    <n-form-item-gi label="同步间隔 (分钟)"><n-input-number v-model:value="form.gh_nodes_interval" :min="1" :max="1440" style="width: 100%" /></n-form-item-gi>
                    <n-form-item-gi label="仓库地址"><n-input v-model:value="form.gh_nodes_repo" placeholder="owner/repo，如 moneyfly006/nodes" /></n-form-item-gi>
                    <n-form-item-gi label="分支"><n-input v-model:value="form.gh_nodes_branch" placeholder="main" /></n-form-item-gi>
                    <n-form-item-gi label="仓库内目录"><n-input v-model:value="form.gh_nodes_path" placeholder="nodes" /></n-form-item-gi>
                    <n-form-item-gi label="GitHub Token" span="2"><n-input v-model:value="form.gh_nodes_token" type="password" show-password-on="click" placeholder="ghp_xxxxxxxxxxxx" /></n-form-item-gi>
                  </n-grid>
                  <n-space style="margin-top: 16px;">
                    <n-button :loading="testingGithubNodes" @click="handleTestGithubNodes">测试连接</n-button>
                    <n-button type="primary" :loading="syncingGithubNodes" @click="handleSyncGithubNodes">立即同步</n-button>
                  </n-space>
                  <n-divider />

                  <n-h3 prefix="bar">同步状态</n-h3>
                  <n-space align="center" :size="24" style="margin-bottom: 12px;">
                    <n-space align="center" :size="8"><n-text depth="2">最近同步：</n-text><n-text>{{ ghStatus.last_sync_at || '从未同步' }}</n-text></n-space>
                    <n-space align="center" :size="8">
                      <n-text depth="2">上次结果：</n-text>
                      <n-tag v-if="ghStatus.last_result === 'success'" type="success" :bordered="false">成功（{{ ghStatus.last_file_count }} 个文件）</n-tag>
                      <n-tag v-else-if="ghStatus.last_result === 'error'" type="error" :bordered="false">失败</n-tag>
                      <n-tag v-else :bordered="false">—</n-tag>
                    </n-space>
                    <n-tag v-if="ghStatus.running" type="info" :bordered="false">同步中…</n-tag>
                    <n-tag v-else-if="ghStatus.scheduled && form.gh_nodes_enabled" type="info" :bordered="false">定时运行中（每 {{ ghStatus.interval_minutes }} 分钟）</n-tag>
                    <n-button quaternary size="small" @click="loadGithubNodesStatus">
                      <template #icon><n-icon><refresh-outline /></n-icon></template>
                      刷新
                    </n-button>
                  </n-space>
                  <n-text v-if="ghStatus.last_result === 'error' && ghStatus.last_error" type="error" style="display: block; margin-bottom: 12px; font-size: 13px;">
                    错误信息：{{ ghStatus.last_error }}
                  </n-text>

                  <n-h3 prefix="bar">已同步文件（外链地址）</n-h3>
                  <!-- 手机端：外链地址很长，包 .table-scroll 横向滚动 -->
                  <div class="table-scroll" v-if="ghStatus.files && ghStatus.files.length > 0">
                  <n-table :bordered="false" :single-line="false" size="small">
                    <thead>
                      <tr>
                        <th>文件名</th>
                        <th>大小</th>
                        <th>更新时间</th>
                        <th>外链地址</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="f in ghStatus.files" :key="f.path">
                        <td>{{ f.path }}</td>
                        <td>{{ formatSize(f.size) }}</td>
                        <td>{{ f.updated_at }}</td>
                        <td><n-text code style="font-size: 12px;">{{ nodesBaseUrl + f.path }}</n-text></td>
                      </tr>
                    </tbody>
                  </n-table>
                  </div>
                  <n-empty v-else description="暂无已同步文件，请先填写 Token 并点击立即同步" style="padding: 24px 0" />

                  <n-divider />
                  <n-h3 prefix="bar">同步日志</n-h3>
                  <n-space style="margin-bottom: 12px;">
                    <n-button quaternary size="small" @click="loadGithubNodesLogs">
                      <template #icon><n-icon><refresh-outline /></n-icon></template>
                      刷新日志
                    </n-button>
                    <n-button quaternary size="small" @click="handleClearGithubNodesLogs">清空日志</n-button>
                  </n-space>
                  <div class="log-viewer">
                    <div v-if="ghLogs.length === 0" class="log-empty">暂无日志</div>
                    <div v-for="(entry, index) in ghLogs" :key="index" class="log-entry" :class="'log-' + entry.level">
                      <span class="log-time">{{ entry.time }}</span>
                      <span class="log-level">[{{ entry.level.toUpperCase() }}]</span>
                      <span class="log-message">{{ entry.message }}</span>
                    </div>
                  </div>
                </div>

                <!-- 软件下载 -->
                <div v-else-if="activeTab === 'downloads'" key="downloads">
                  <n-alert type="info" style="margin-bottom: 24px;">
                    配置后会显示在用户端仪表盘的软件下载区域和帮助页面。留空的客户端不会对用户展示。
                    <br />支持 <b>GitHub 全自动下载</b>：点击「自动」按钮（或一键配置）为支持的客户端填入 <n-text code>pan://</n-text> 标记，
                    用户点击下载时将自动检测最新版本并匹配对应平台/架构的安装包，经国内加速镜像直接下载。
                    macOS 区分 <b>Apple 芯片</b> 与 <b>Intel 芯片</b> 两个版本。
                  </n-alert>

                  <n-space style="margin-bottom: 16px;" :wrap="true">
                    <n-button type="primary" :loading="autoConfigAll" @click="handleAutoConfigAll">
                      <template #icon><n-icon><DownloadOutline /></n-icon></template>
                      一键自动配置全部支持项
                    </n-button>
                    <n-button :loading="softwareSyncing" @click="handleSoftwareSync">
                      <template #icon><n-icon><RefreshOutline /></n-icon></template>
                      立即检测 GitHub 最新版
                    </n-button>
                    <n-text depth="3" v-if="softwareSyncInfo">{{ softwareSyncInfo }}</n-text>
                  </n-space>

                  <n-collapse arrow-placement="right" :default-expanded-names="['windows', 'android', 'macos', 'ios']">
                    <n-collapse-item v-for="group in softwareGroups" :key="group.name" :title="group.title" :name="group.name">
                      <n-grid :cols="appStore.isMobile ? 1 : 2" :x-gap="32">
                        <n-form-item-gi v-for="item in group.items" :key="item.key" :label="item.label">
                          <n-input v-model:value="form[item.key]" :placeholder="item.auto ? 'https://... 或点自动' : 'https://...'" clearable>
                            <template #suffix>
                              <n-button v-if="item.auto" size="tiny" quaternary type="primary" @click="autoFill(item.key)">自动</n-button>
                            </template>
                          </n-input>
                        </n-form-item-gi>
                      </n-grid>
                    </n-collapse-item>
                  </n-collapse>

                  <n-divider />
                  <n-h3 prefix="bar">版本检测（GitHub 最新版 ↔ 已检出）</n-h3>
                  <n-alert type="info" :bordered="false" style="margin-bottom: 12px;">
                    点击「立即检测 GitHub 最新版」后，后台查询各软件仓库的最新 Release；有更新时自动更新下载链接并在此列出。
                  </n-alert>
                  <n-data-table
                    v-if="versionRows.length"
                    :columns="versionColumns"
                    :data="versionRows"
                    :loading="versionChecking"
                    :pagination="false"
                    :bordered="false"
                    size="small"
                    :scroll-x="900"
                  />
                  <n-empty v-else-if="!versionChecking" description="尚未检测版本，点击上方按钮开始" style="padding: 24px 0" />
                </div>

                <!-- 协议过滤 -->
                <div v-else-if="activeTab === 'protocol'" key="protocol">
                  <n-alert type="info" style="margin-bottom: 24px;">
                    控制每种订阅格式包含哪些代理协议。取消勾选的协议将不会出现在对应的订阅配置中。未配置时默认包含所有协议。
                  </n-alert>

                  <n-h3 prefix="bar">Clash / Stash 订阅协议</n-h3>
                  <n-checkbox-group v-model:value="protocolFilter.clash_protocols">
                    <n-space>
                      <n-checkbox v-for="p in ALL_PROTOCOLS" :key="'clash-'+p" :value="p" :label="p" />
                    </n-space>
                  </n-checkbox-group>

                  <n-divider />

                  <n-h3 prefix="bar">通用订阅协议 (Shadowrocket / Surge / QuantumultX / Loon / SingBox)</n-h3>
                  <n-checkbox-group v-model:value="protocolFilter.universal_protocols">
                    <n-space>
                      <n-checkbox v-for="p in ALL_PROTOCOLS" :key="'uni-'+p" :value="p" :label="p" />
                    </n-space>
                  </n-checkbox-group>

                  <n-divider />
                  <n-button type="primary" :loading="savingProtocol" @click="handleSaveProtocolFilter">保存协议过滤设置</n-button>
                </div>
              </transition>
            </div>
          </n-spin>
        </div>
      </div>
    </n-card>

    <!-- 移动端悬浮保存按钮 -->
    <div class="mobile-fab" v-if="appStore.isMobile">
      <n-button circle type="primary" size="large" :loading="saving" aria-label="保存设置" @click="handleSave">
        <template #icon><n-icon><save-outline /></n-icon></template>
      </n-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, watch, h } from 'vue'
import ListPagination from '../components/ListPagination.vue'
import { useMessage, useDialog, NTag } from 'naive-ui'
import {
  SaveOutline, SettingsOutline, RocketOutline, CardOutline,
  MailOutline, NotificationsOutline, ShieldCheckmarkOutline, RefreshOutline,
  FunnelOutline, CloudDownloadOutline, DownloadOutline, GitBranchOutline, GlobeOutline } from '@vicons/ionicons5'
import { getSettings, updateSettings, getDomainSettings, applyDomainSettings, sendTestEmail, testBark, createBackup, listBackups, restoreBackup, listGitHubBackups, restoreGitHubBackup, updateGeoIPFiles, getGeoIPUpdateStatus, backfillLocations, recomputeLocations, cleanOldLogs, getProtocolFilter, updateProtocolFilter, getGithubNodesStatus, testGithubNodes, syncGithubNodes, getGithubNodesLogs, clearGithubNodesLogs, runSoftwareSync, checkSoftwareVersions } from '@/api/admin'
import { formatDateTime } from '@/utils/date'
import { formatSize } from '@/utils/format'
import { useAppStore } from '@/stores/app'

const appStore = useAppStore()
const message = useMessage()
const dialog = useDialog()

const activeTab = ref('basic')
const loading = ref(false)
const saving = ref(false)
const sendingTest = ref(false)
const testingBark = ref(false)
const backupCreating = ref(false)
const cleaningLogs = ref(false)
// GeoIP 后台更新任务的状态（前端轮询展示进度）
const geoIPUpdating = ref(false)
const geoIPMessage = ref('')
const geoIPResults = ref<any[]>([])
const geoIPHasFailure = computed(() => geoIPResults.value.some((r: any) => !r.ok))
const backfilling = ref(false)
const recomputing = ref(false)
let geoIPTimer: any = null
const testEmail = ref('')
const backupList = ref<any[]>([])
const backupListLoading = ref(false)
const restoringPath = ref('')
const restoreSource = ref<'local' | 'github'>('local')
const githubBackupList = ref<any[]>([])
const githubBackupListLoading = ref(false)
const filterYear = ref<string | null>(null)
const filterMonth = ref<string | null>(null)
// 备份列表分页（备份历史可能很多，翻页避免拉长页面）
const backupPage = ref(1)
const backupPageSize = ref(10)

const activeBackupList = computed(() => {
  if (restoreSource.value === 'github') {
    return githubBackupList.value.map(b => {
      const rel = (b.path as string).replace(/^backups\//, '')
      return { ...b, rel_path: rel, folder: rel.replace('/' + b.name, '') }
    })
  }
  return backupList.value.map(b => ({ ...b, rel_path: b.path, folder: (b.path as string).replace('/' + b.filename, '') }))
})

const availableYears = computed(() => {
  const years = new Set<string>()
  for (const b of activeBackupList.value) {
    const parts = (b.rel_path as string).split('/')
    if (parts.length >= 2) years.add(parts[0])
  }
  return Array.from(years).sort().reverse().map(y => ({ label: y + ' 年', value: y }))
})

const availableMonths = computed(() => {
  const months = new Set<string>()
  for (const b of activeBackupList.value) {
    const parts = (b.rel_path as string).split('/')
    if (parts.length >= 2 && (!filterYear.value || parts[0] === filterYear.value)) {
      months.add(parts[1])
    }
  }
  return Array.from(months).sort().reverse().map(m => ({ label: m + ' 月', value: m }))
})

const filteredBackupList = computed(() => {
  return activeBackupList.value.filter(b => {
    const parts = (b.rel_path as string).split('/')
    if (filterYear.value && parts[0] !== filterYear.value) return false
    if (filterMonth.value && parts[1] !== filterMonth.value) return false
    return true
  })
})

// 备份列表分页切片（与全站列表分页一致：翻页保留数据、无闪烁）
const pagedBackupList = computed(() => {
  const start = (backupPage.value - 1) * backupPageSize.value
  return filteredBackupList.value.slice(start, start + backupPageSize.value)
})

// 筛选变化时回到第 1 页
watch([filterYear, filterMonth, restoreSource], () => { backupPage.value = 1 })

// ===== 域名设置（站点域名 / 订阅专用域名 / 备用域名）=====
const domainForm = ref({
  site_url: '',
  subscription_domain: '',
  backup_site_url: '',
  mirrorsText: '',
})
const domainChecks = ref<any[]>([])
const domainResult = ref<any>(null)
const applyingDomain = ref(false)
const checkingDomain = ref(false)

const loadDomainSettings = async () => {
  checkingDomain.value = true
  try {
    const res: any = await getDomainSettings()
    const d = res.data || {}
    domainForm.value = {
      site_url: d.site_url || '',
      subscription_domain: d.subscription_domain || '',
      backup_site_url: d.backup_site_url || '',
      mirrorsText: (d.subscription_mirrors || []).join(','),
    }
    domainChecks.value = d.checks || []
  } catch (e: any) {
    message.error(e?.message || '读取域名设置失败')
  } finally {
    checkingDomain.value = false
  }
}

// 一键应用并体检：保存 → 后端清缓存立即生效 → 逐域名体检（解析/证书/接口/跳转）
const handleApplyDomain = async () => {
  applyingDomain.value = true
  try {
    const mirrors = String(domainForm.value.mirrorsText || '')
      .split(/[,\n;\s]+/)
      .map((x) => x.trim())
      .filter(Boolean)
    const res: any = await applyDomainSettings({
      site_url: domainForm.value.site_url,
      subscription_domain: domainForm.value.subscription_domain,
      backup_site_url: domainForm.value.backup_site_url,
      subscription_mirrors: mirrors,
    })
    const d = res.data || {}
    domainChecks.value = d.checks || []
    domainResult.value = d
    if (d.failing) {
      message.warning(d.message || '已应用，但有域名未通过体检')
    } else {
      message.success('域名设置已应用，全部域名体检通过')
    }
  } catch (e: any) {
    message.error(e?.message || '应用失败')
  } finally {
    applyingDomain.value = false
  }
}

const menuOptions = [
  { label: '基础设置', key: 'basic', icon: SettingsOutline },
  { label: '运营参数', key: 'operation', icon: RocketOutline },
  { label: '支付网关', key: 'payment', icon: CardOutline },
  { label: '邮件服务', key: 'email', icon: MailOutline },
  { label: '通知监控', key: 'notify', icon: NotificationsOutline },
  { label: '安全维护', key: 'security', icon: ShieldCheckmarkOutline },
  { label: '备份恢复', key: 'backup', icon: CloudDownloadOutline },
  { label: 'GitHub 文件同步', key: 'github_nodes', icon: GitBranchOutline },
  { label: '软件下载', key: 'downloads', icon: DownloadOutline },
  { label: '协议过滤', key: 'protocol', icon: FunnelOutline },
  { label: '域名设置', key: 'domain', icon: GlobeOutline },
]

const encryptionOptions = [
  { label: '无 (Plain)', value: 'none' },
  { label: 'STARTTLS (587)', value: 'tls' },
  { label: 'SSL/TLS (465)', value: 'ssl' }
]

const form = ref<Record<string, any>>({
  site_name: '', site_description: '', site_url: '', site_icon: '',
  register_enabled: true, register_email_verify: false, register_invite_required: false,
  invite_default_inviter_reward: 0, invite_default_invitee_reward: 0,
  default_subscribe_days: 0, default_device_limit: 3,
  telegram_login_enabled: false,
  smtp_host: '', smtp_port: 465, smtp_username: '', smtp_password: '', smtp_encryption: 'ssl', smtp_from_email: '',
  pay_alipay_enabled: false, pay_alipay_sandbox: false, pay_alipay_app_id: '', pay_alipay_private_key: '', pay_alipay_public_key: '',
  payment_public_base_url: '', pay_alipay_notify_url: '', pay_alipay_return_url: '',
  pay_epay_enabled: false, pay_epay_gateway: '', pay_epay_merchant_id: '', pay_epay_secret_key: '',
  pay_codepay_enabled: false, pay_codepay_gateway: '', pay_codepay_merchant_id: '', pay_codepay_secret_key: '',
  pay_codepay_base_url: '', pay_codepay_notify_url: '', pay_codepay_return_url: '',
  pay_codepay_alipay_enabled: true, pay_codepay_wxpay_enabled: false,
  pay_stripe_enabled: false, pay_stripe_publishable_key: '', pay_stripe_secret_key: '', pay_stripe_webhook_secret: '', pay_stripe_exchange_rate: 7.2,
  pay_balance_enabled: true,
  notify_email_enabled: false, notify_admin_email: '',
  notify_telegram_enabled: false, notify_telegram_bot_token: '', notify_telegram_chat_id: '',
  notify_bark_enabled: false, notify_bark_server: '', notify_bark_device_key: '',
  notify_new_user: false, notify_new_order: false, notify_payment_success: false, notify_new_ticket: false,
  notify_recharge_success: false, notify_subscription_reset: false, notify_abnormal_login: false,
  notify_unpaid_order: false, notify_expiry_reminder: false,
  user_notify_welcome: true, user_notify_payment: true, user_notify_expiry: true,
  user_notify_expired: true, user_notify_reset: true, user_notify_account_status: true,
  user_notify_unpaid_order: true,
  max_login_attempts: 5, login_lockout_minutes: 30, ip_whitelist: '',
  log_retention_days: 90,
  backup_github_enabled: false, backup_github_token: '', backup_github_repo: '',
  backup_auto_enabled: false, backup_auto_time: '03:00',
  gh_nodes_enabled: false, gh_nodes_token: '', gh_nodes_repo: 'moneyfly006/nodes',
  gh_nodes_branch: 'main', gh_nodes_path: 'nodes', gh_nodes_interval: 10,
  checkin_enabled: true, checkin_min_reward: 10, checkin_max_reward: 50,
  client_mclash_windows_url: '', client_mclash_android_url: '',
  client_mclash_macos_url: '', client_mclash_macos_arm_url: '',
  client_clash_windows_url: '', client_v2rayn_url: '', client_clashparty_windows_url: '',
  client_hiddify_windows_url: '', client_flclash_windows_url: '',
  client_clash_android_url: '', client_v2rayng_url: '', client_hiddify_android_url: '',
  client_flclash_macos_url: '', client_flclash_macos_arm_url: '',
  client_clashparty_macos_url: '', client_clashparty_macos_arm_url: '',
  client_clashverge_windows_url: '', client_clashverge_macos_url: '', client_clashverge_macos_arm_url: '',
  client_v2rayn_macos_url: '', client_v2rayn_macos_arm_url: '',
  client_hiddify_macos_url: '', client_hiddify_macos_arm_url: '',
  client_flclash_android_url: '',
  client_shadowrocket_url: '', client_stash_url: '',
  client_singbox_url: ''
})

const ALL_PROTOCOLS = [
  'vmess', 'vless', 'trojan', 'ss', 'ssr', 'hysteria', 'hysteria2',
  'tuic', 'anytls', 'socks', 'socks5', 'http', 'wireguard'
]
const protocolFilter = ref({
  clash_protocols: [...ALL_PROTOCOLS],
  universal_protocols: [...ALL_PROTOCOLS]
})
const savingProtocol = ref(false)

const loadProtocolFilter = async () => {
  try {
    const res = await getProtocolFilter()
    if (res.code === 0 && res.data) {
      if (res.data.clash_protocols) protocolFilter.value.clash_protocols = res.data.clash_protocols
      if (res.data.universal_protocols) protocolFilter.value.universal_protocols = res.data.universal_protocols
    }
  } catch {}
}

const handleSaveProtocolFilter = async () => {
  savingProtocol.value = true
  try {
    const res = await updateProtocolFilter(protocolFilter.value)
    if (res.code === 0) message.success('协议过滤设置已保存')
  } finally {
    savingProtocol.value = false
  }
}


const loadSettings = async () => {
  loading.value = true
  try {
    const res = await getSettings()
    if (res.code === 0 && res.data) {
      const data = res.data as Record<string, any>
      for (const key of Object.keys(form.value)) {
        if (key in data) {
          if (typeof form.value[key] === 'boolean') {
            form.value[key] = data[key] === true || data[key] === 'true' || data[key] === '1'
          } else if (typeof form.value[key] === 'number') {
            form.value[key] = Number(data[key]) || 0
          } else {
            form.value[key] = data[key]
          }
        }
      }
    }
  } finally {
    loading.value = false
  }
}

// 可自动配置的下载键（对应 GitHub Release 仓库，值为 pan://<键> 时自动解析）
const AUTO_DOWNLOAD_KEYS = [
  // 自研客户端优先：与其它客户端同样支持「留空即自动」按 GitHub Release 识别版本
  'client_mclash_windows_url', 'client_mclash_macos_url', 'client_mclash_macos_arm_url', 'client_mclash_android_url',
  'client_v2rayn_url', 'client_clashparty_windows_url', 'client_hiddify_windows_url',
  'client_flclash_windows_url', 'client_clashverge_windows_url',
  'client_clash_android_url', 'client_v2rayng_url', 'client_hiddify_android_url',
  'client_flclash_android_url',
  'client_flclash_macos_url', 'client_flclash_macos_arm_url',
  'client_clashparty_macos_url', 'client_clashparty_macos_arm_url',
  'client_clashverge_macos_url', 'client_clashverge_macos_arm_url',
  'client_v2rayn_macos_url', 'client_v2rayn_macos_arm_url',
  'client_hiddify_macos_url', 'client_hiddify_macos_arm_url',
]

// 软件下载配置分组（完整覆盖：软件 × 平台 × 架构，macOS 区分 Intel/Apple 芯片）
// 自研客户端 Mclash 固定排在各平台首位（用户端与后台都优先推荐）
const softwareGroups = [
  {
    name: 'windows', title: 'Windows 客户端',
    items: [
      { key: 'client_mclash_windows_url', label: 'Mclash（自研 · 推荐）', auto: true },
      { key: 'client_clash_windows_url', label: 'Clash for Windows', auto: false },
      { key: 'client_v2rayn_url', label: 'V2rayN', auto: true },
      { key: 'client_clashparty_windows_url', label: 'Clash Party', auto: true },
      { key: 'client_clashverge_windows_url', label: 'Clash Verge', auto: true },
      { key: 'client_hiddify_windows_url', label: 'Hiddify', auto: true },
      { key: 'client_flclash_windows_url', label: 'FlClash', auto: true },
    ],
  },
  {
    name: 'android', title: 'Android 客户端',
    items: [
      { key: 'client_mclash_android_url', label: 'Mclash（自研 · 推荐）', auto: true },
      { key: 'client_clash_android_url', label: 'Clash Meta', auto: true },
      { key: 'client_v2rayng_url', label: 'V2rayNG', auto: true },
      { key: 'client_hiddify_android_url', label: 'Hiddify', auto: true },
      { key: 'client_flclash_android_url', label: 'FlClash', auto: true },
    ],
  },
  {
    name: 'macos', title: 'macOS 客户端（Intel / Apple 芯片）',
    items: [
      { key: 'client_mclash_macos_arm_url', label: 'Mclash（自研 · Apple 芯片）', auto: true },
      { key: 'client_mclash_macos_url', label: 'Mclash（自研 · Intel 芯片）', auto: true },
      { key: 'client_flclash_macos_url', label: 'FlClash (Intel)', auto: true },
      { key: 'client_flclash_macos_arm_url', label: 'FlClash (Apple 芯片)', auto: true },
      { key: 'client_clashparty_macos_url', label: 'Clash Party (Intel)', auto: true },
      { key: 'client_clashparty_macos_arm_url', label: 'Clash Party (Apple 芯片)', auto: true },
      { key: 'client_clashverge_macos_url', label: 'Clash Verge (Intel)', auto: true },
      { key: 'client_clashverge_macos_arm_url', label: 'Clash Verge (Apple 芯片)', auto: true },
      { key: 'client_v2rayn_macos_url', label: 'V2rayN (Intel)', auto: true },
      { key: 'client_v2rayn_macos_arm_url', label: 'V2rayN (Apple 芯片)', auto: true },
      { key: 'client_hiddify_macos_url', label: 'Hiddify (Intel)', auto: true },
      { key: 'client_hiddify_macos_arm_url', label: 'Hiddify (Apple 芯片)', auto: true },
    ],
  },
  {
    name: 'ios', title: 'iOS 客户端',
    items: [
      { key: 'client_shadowrocket_url', label: 'Shadowrocket', auto: false },
      { key: 'client_stash_url', label: 'Stash', auto: false },
    ],
  },
]

// 版本检测状态
const softwareSyncing = ref(false)
const softwareSyncInfo = ref('')
const versionChecking = ref(false)
const versionRows = ref<any[]>([])
const versionColumns = [
  { title: '软件', key: 'name', width: 110 },
  { title: '平台/架构', key: 'label', width: 170 },
  { title: 'GitHub 版本', key: 'github_version', width: 110, render: (row: any) => row.github_version ? `v${row.github_version}` : h(NTag, { type: 'error', size: 'small' }, { default: () => '获取失败' }) },
  { title: '已检出版本', key: 'checked_version', width: 110, render: (row: any) => row.checked_version ? `v${row.checked_version}` : '未检出' },
  { title: '匹配文件', key: 'file_name', minWidth: 220, ellipsis: { tooltip: true } },
  { title: '状态', key: 'status', width: 100, render: (row: any) => {
    if (row.custom) return h(NTag, { type: 'warning', size: 'small' }, { default: () => '自定义链接' })
    if (row.up_to_date) return h(NTag, { type: 'success', size: 'small' }, { default: () => '已是最新' })
    if (row.checked_version) return h(NTag, { type: 'warning', size: 'small' }, { default: () => '待更新' })
    return h(NTag, { type: 'info', size: 'small' }, { default: () => '待检出' })
  } },
]

// 立即检测 GitHub 最新版
const handleSoftwareSync = async () => {
  softwareSyncing.value = true
  softwareSyncInfo.value = '正在检测 GitHub 最新版本...'
  try {
    await runSoftwareSync()
    softwareSyncInfo.value = '检测完成'
    message.success('版本检测完成')
    await loadVersionCheck()
  } catch (e: any) {
    softwareSyncInfo.value = ''
    message.error(e?.message || '检测失败')
  } finally {
    softwareSyncing.value = false
  }
}

// 加载版本对照
const loadVersionCheck = async () => {
  versionChecking.value = true
  try {
    const res = await checkSoftwareVersions()
    versionRows.value = res.data?.list || []
  } catch { /* 忽略 */ }
  finally { versionChecking.value = false }
}

// 自动填入单个配置项（pan:// 标记）
const autoFill = (key: string) => {
  form.value[key] = 'pan://' + key
  message.success('已设置为自动下载（保存后生效）')
}

// 一键自动配置全部支持项
const autoConfigAll = ref(false)
const handleAutoConfigAll = async () => {
  autoConfigAll.value = true
  try {
    AUTO_DOWNLOAD_KEYS.forEach(key => { form.value[key] = 'pan://' + key })
    message.success(`已自动配置 ${AUTO_DOWNLOAD_KEYS.length} 个客户端，请点击保存`)
  } finally {
    autoConfigAll.value = false
  }
}

const handleSave = async () => {
  saving.value = true
  try {
    const res = await updateSettings(form.value)
    if (res.code === 0) {
      message.success('系统配置已持久化保存')
      await loadSettings()
      // 更新页面标题和图标
      if (form.value.site_name) document.title = form.value.site_name
      if (form.value.site_icon) {
        const link = document.querySelector("link[rel*='icon']") as HTMLLinkElement
        if (link) link.href = form.value.site_icon
      }
    } else {
      message.error(res.message || '保存失败')
    }
  } catch (e: any) {
    message.error(e?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

const handleIconUpload = async (options: any) => {
  const file = options.file.file
  if (!file) return

  // 压缩图片
  const img = new Image()
  const reader = new FileReader()

  reader.onload = (e) => {
    img.src = e.target?.result as string
  }

  img.onload = () => {
    const canvas = document.createElement('canvas')
    const ctx = canvas.getContext('2d')

    // 限制最大尺寸
    const maxSize = 64
    let width = img.width
    let height = img.height

    if (width > maxSize || height > maxSize) {
      if (width > height) {
        height = (height / width) * maxSize
        width = maxSize
      } else {
        width = (width / height) * maxSize
        height = maxSize
      }
    }

    canvas.width = width
    canvas.height = height
    ctx?.drawImage(img, 0, 0, width, height)

    // 转换为 base64，质量 0.8
    form.value.site_icon = canvas.toDataURL('image/png', 0.8)
    message.success('图标已上传，请点击保存按钮')
  }

  reader.readAsDataURL(file)
}

const handleSendTestEmail = async () => {
  if (!testEmail.value) return message.warning('请输入测试邮箱')
  sendingTest.value = true
  try {
    await sendTestEmail({ email: testEmail.value })
    message.success('测试邮件已发出')
  } catch (e: any) {
    message.error(e?.response?.data?.message || e?.message || '测试邮件发送失败')
  } finally { sendingTest.value = false }
}

const handleTestBark = async () => {
  testingBark.value = true
  try {
    await testBark()
    message.success('Bark 测试消息已发送')
  } catch (e: any) {
    message.error(e.response?.data?.message || 'Bark 测试失败')
  } finally { testingBark.value = false }
}

const handleCreateBackup = async () => {
  backupCreating.value = true
  try {
    await createBackup()
    message.success('数据库备份已生成在服务器 backups 目录')
    await loadBackupList()
  } finally { backupCreating.value = false }
}

const loadBackupList = async () => {
  backupListLoading.value = true
  try {
    const res = await listBackups()
    if (res.code === 0 && res.data) {
      backupList.value = res.data
      if (restoreSource.value === 'local' && !filterYear.value && res.data.length > 0) {
        const firstPath = (res.data[0].path as string).split('/')
        if (firstPath.length >= 2) {
          filterYear.value = firstPath[0]
          filterMonth.value = firstPath[1]
        }
      }
    }
  } finally { backupListLoading.value = false }
}

const loadGitHubBackupList = async () => {
  githubBackupListLoading.value = true
  try {
    const res = await listGitHubBackups()
    if (res.code === 0 && res.data) {
      githubBackupList.value = res.data
      if (!filterYear.value && res.data.length > 0) {
        const rel = (res.data[0].path as string).replace(/^backups\//, '')
        const parts = rel.split('/')
        if (parts.length >= 2) {
          filterYear.value = parts[0]
          filterMonth.value = parts[1]
        }
      }
    }
  } catch (e: any) {
    message.error(e.response?.data?.message || '获取 GitHub 备份列表失败')
  } finally { githubBackupListLoading.value = false }
}

const handleSwitchSource = (source: 'local' | 'github') => {
  restoreSource.value = source
  filterYear.value = null
  filterMonth.value = null
  if (source === 'local') {
    loadBackupList()
  } else {
    loadGitHubBackupList()
  }
}

const handleRefreshList = () => {
  if (restoreSource.value === 'local') {
    loadBackupList()
  } else {
    loadGitHubBackupList()
  }
}

// ── GitHub 节点同步 ──
const ghStatus = ref<any>({})
const ghLogs = ref<any[]>([])
const testingGithubNodes = ref(false)
const syncingGithubNodes = ref(false)
let ghStatusTimer: ReturnType<typeof setInterval> | null = null

const nodesBaseUrl = computed(() => (form.value.site_url || window.location.origin).replace(/\/+$/, '') + '/nodes/')

const loadGithubNodesStatus = async () => {
  try {
    const res = await getGithubNodesStatus()
    if (res.code === 0 && res.data) ghStatus.value = res.data
  } catch {}
}

const loadGithubNodesLogs = async () => {
  try {
    const res = await getGithubNodesLogs()
    if (res.code === 0) ghLogs.value = res.data || []
  } catch {}
}

const handleTestGithubNodes = async () => {
  testingGithubNodes.value = true
  try {
    // 表单中可能是掩码占位（****），此时不传 token，让后端使用已保存的真实值
    const tokenVal = form.value.gh_nodes_token.startsWith('****') ? '' : form.value.gh_nodes_token
    const res = await testGithubNodes({
      token: tokenVal,
      repo: form.value.gh_nodes_repo,
      branch: form.value.gh_nodes_branch,
      path: form.value.gh_nodes_path
    })
    if (res.code === 0) message.success(res.data?.message || '连接成功')
  } catch (e: any) {
    message.error(e.response?.data?.message || '连接失败')
  } finally {
    testingGithubNodes.value = false
  }
}

const handleSyncGithubNodes = async () => {
  syncingGithubNodes.value = true
  try {
    await syncGithubNodes()
    message.success('同步任务已启动')
    loadGithubNodesStatus()
    loadGithubNodesLogs()
  } catch (e: any) {
    message.error(e.response?.data?.message || '启动同步失败')
  } finally {
    syncingGithubNodes.value = false
  }
}

const handleClearGithubNodesLogs = async () => {
  try {
    await clearGithubNodesLogs()
    ghLogs.value = []
    message.success('日志已清空')
  } catch (e: any) {
    // 用户主动点的写操作失败必须给出提示，否则点了没反应、以为已经清空
    message.error(e?.message || '清空日志失败')
  }
}

const handleRestore = (item: any) => {
  const isGitHub = restoreSource.value === 'github'
  const displayName = item.name || item.filename
  dialog.warning({
    title: '确认恢复数据库',
    content: `即将用${isGitHub ? ' GitHub 上的' : ''}备份文件「${displayName}」替换当前数据库。系统将在恢复前自动创建安全备份。此操作不可撤销，是否继续？`,
    positiveText: '确认恢复',
    negativeText: '取消',
    onPositiveClick: async () => {
      restoringPath.value = item.rel_path
      try {
        let res: any
        if (isGitHub) {
          res = await restoreGitHubBackup({ path: item.path, download_url: item.download_url })
        } else {
          res = await restoreBackup({ path: item.path })
        }
        if (res.code === 0) {
          message.success(`数据库恢复成功！恢复前安全备份: ${res.data.safety_backup}`)
          handleRefreshList()
        }
      } catch (e: any) {
        message.error(e.response?.data?.message || '恢复失败')
      } finally {
        restoringPath.value = ''
      }
    }
  })
}

const handleCleanOldLogs = async () => {
  if (!form.value.log_retention_days || form.value.log_retention_days < 1) {
    message.warning('请先设置有效的日志保留天数')
    return
  }
  cleaningLogs.value = true
  try {
    // Save the retention setting first
    await updateSettings({ log_retention_days: form.value.log_retention_days })
    const res = await cleanOldLogs()
    if (res.data && res.data.total_deleted !== undefined) {
      message.success(`清理完成：共删除 ${res.data.total_deleted} 条 ${res.data.retention_days} 天前的日志记录`)
    } else {
      message.success('日志清理完成')
    }
  } finally { cleaningLogs.value = false }
}

const handleUpdateGeoIP = async () => {
  try {
    await updateGeoIPFiles()
  } catch (e: any) {
    message.error(e?.message || '启动 GeoIP 更新失败')
    return
  }
  // 后台任务：下载 100MB+ 需要时间，必须轮询展示进度，否则用户只会看到“没反应”
  geoIPUpdating.value = true
  geoIPMessage.value = '任务已启动，正在后台下载…'
  geoIPResults.value = []
  message.success('GeoIP 更新已在后台启动')
  pollGeoIPStatus()
}

const pollGeoIPStatus = async () => {
  if (geoIPTimer) clearInterval(geoIPTimer)
  const tick = async () => {
    try {
      const res: any = await getGeoIPUpdateStatus()
      const d = res.data || {}
      geoIPMessage.value = d.message || ''
      geoIPResults.value = Array.isArray(d.results) ? d.results : []
      if (!d.running) {
        geoIPUpdating.value = false
        if (geoIPTimer) { clearInterval(geoIPTimer); geoIPTimer = null }
        const results = d.results || []
        const okCount = results.filter((r: any) => r.ok).length
        if (results.length && okCount === results.length) {
          message.success('GeoIP 数据库更新完成，已重新加载')
        } else if (results.length) {
          message.warning(`更新完成：成功 ${okCount}/${results.length}，失败原因见下方列表`)
        }
      }
    } catch {
      // 轮询失败静默，下一轮重试
    }
  }
  await tick()
  geoIPTimer = setInterval(tick, 3000)
}

// 回填历史地区：修复 ip2region 加载错误期间写入的“未知”（含 devices 表）
const handleBackfillLocations = async () => {
  backfilling.value = true
  try {
    const res: any = await backfillLocations()
    const detail = res.data?.backfilled || {}
    const parts = Object.entries(detail)
      .filter(([, v]) => Number(v) > 0)
      .map(([k, v]) => `${k} ${v} 条`)
    message.success(parts.length ? `回填完成：${parts.join('，')}` : '回填完成（没有需要更新的记录）')
  } catch (e: any) {
    message.error(e?.message || '回填失败')
  } finally {
    backfilling.value = false
  }
}

// 重算全部地区：历史上地区串取错了字段（城市被当成省份、ISP 被当成城市），
// 存成「中国 郑州市 电信」这类值；此操作按当前解析规则重算所有有 IP 的行。
const handleRecomputeLocations = async () => {
  dialog.warning({
    title: '重算全部地区',
    content: '将按当前解析规则重算所有含 IP 的记录的地区字段（只写地区列，查不到时保留原值），数据量大时耗时较长。确定继续？',
    positiveText: '开始重算',
    negativeText: '取消',
    onPositiveClick: async () => {
      recomputing.value = true
      try {
        const res: any = await recomputeLocations()
        const detail = res.data?.backfilled || {}
        const parts = Object.entries(detail)
          .filter(([, v]) => Number(v) > 0)
          .map(([k, v]) => `${k} ${v} 条`)
        message.success(parts.length ? `重算完成：${parts.join('，')}` : '重算完成（没有需要更新的记录）')
      } catch (e: any) {
        message.error(e?.message || '重算失败')
      } finally {
        recomputing.value = false
      }
    },
  })
}

onBeforeUnmount(() => { if (geoIPTimer) clearInterval(geoIPTimer) })

onMounted(() => { loadSettings(); loadProtocolFilter(); loadVersionCheck() })

watch(activeTab, (tab) => {
  if (tab === 'domain') loadDomainSettings()
  if (tab === 'backup') loadBackupList()
  if (tab === 'github_nodes') {
    loadGithubNodesStatus()
    loadGithubNodesLogs()
    if (ghStatusTimer) clearInterval(ghStatusTimer)
    ghStatusTimer = setInterval(() => {
      loadGithubNodesStatus()
      if (ghStatus.value.running) loadGithubNodesLogs()
    }, 3000)
  } else if (ghStatusTimer) {
    clearInterval(ghStatusTimer)
    ghStatusTimer = null
  }
})

onBeforeUnmount(() => {
  if (ghStatusTimer) clearInterval(ghStatusTimer)
})
</script>

<style scoped>
.settings-page {
  padding: 24px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 24px;
}

.page-title {
  margin: 0;
  font-size: 24px;
  font-weight: 700;
  color: var(--n-title-text-color);
}

.page-subtitle {
  margin: 4px 0 0 0;
  color: #888;
  font-size: 14px;
}

.settings-card {
  border-radius: 12px;
  overflow: hidden;
  box-shadow: 0 4px 16px rgba(0,0,0,0.05);
  min-height: 700px;
}

.settings-layout {
  display: flex;
  min-height: 700px;
}

/* 侧边导航区 */
.settings-sidebar {
  width: 240px;
  background: #f9fafb;
  border-right: 1px solid #efeff5;
  padding: 16px 0;
  flex-shrink: 0;
}

.sidebar-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 24px;
  cursor: pointer;
  transition: background-color 0.2s ease, color 0.2s ease;
  color: #666;
}

.sidebar-item:hover {
  background: #f3f4f6;
  color: var(--n-primary-color);
}

.sidebar-item.active {
  background: white;
  color: var(--n-primary-color);
  font-weight: 600;
  border-right: 3px solid var(--n-primary-color);
  margin-right: -1px;
}

.item-label {
  font-size: 14px;
}

/* 内容展示区 */
.settings-content {
  flex: 1;
  background: white;
  padding: 32px 48px;
  overflow-y: auto;
}

.content-inner {
  max-width: 900px;
}

.mobile-fab {
  position: fixed;
  right: 24px;
  bottom: calc(80px + env(safe-area-inset-bottom, 0px));
  z-index: 100;
}

@media (max-width: 992px) {
  .settings-sidebar { width: 180px; }
  .settings-content { padding: 24px 32px; }
}

@media (max-width: 767px) {
  .settings-page { padding: 12px; }
  .settings-layout { flex-direction: column; }
  .settings-sidebar {
    width: 100%;
    display: flex;
    overflow-x: auto;
    padding: 8px;
    border-right: none;
    border-bottom: 1px solid #efeff5;
  }
  .sidebar-item {
    padding: 8px 16px;
    flex-shrink: 0;
    border-right: none !important;
    border-bottom: 2px solid transparent;
  }
  .sidebar-item.active {
    border-bottom: 2px solid var(--n-primary-color);
  }
  .settings-content { padding: 20px 16px; }
  .page-header { flex-direction: column; align-items: flex-start; gap: 16px; }
  .header-right { width: 100%; }
  .header-right .n-button { width: 100%; }

  /* 挂了 .admin-page-shell 后，admin-mobile.css 会给所有卡片内容区加 12px 内边距；
     但本页 settings-card 是「侧边导航 + 表单」App 分栏（content-style="padding:0"），
     再套一层内边距会把分栏挤成内缩的小方块。这里用更高特异度保持 0 内边距。 */
  .settings-page :deep(.settings-card > .n-card__content) {
    padding: 0 !important;
  }
  /* 手机端页面左右留白由全局 .admin-page-shell（gutter 0）+ 滚动内容 10px 提供，
     本页只保留纵向节奏；FAB 悬浮保存按钮会压住内容底部，额外留出 56px 行程。 */
  .settings-page {
    padding-top: 8px;
    padding-bottom: calc(56px + env(safe-area-inset-bottom, 0px));
  }
  /* 桌面为了让左右分栏等高写死了 700px；手机上内容短时会被撑出一大段空白。 */
  .settings-card,
  .settings-layout {
    min-height: 0;
  }
}

/* 切换动画 */
.fade-slide-enter-active, .fade-slide-leave-active {
  transition: opacity 0.25s ease, transform 0.25s ease;
}
.fade-slide-enter-from {
  opacity: 0;
  transform: translateX(10px);
}
.fade-slide-leave-to {
  opacity: 0;
  transform: translateX(-10px);
}

/* GitHub 节点同步日志：基础样式见全局 styles/unified.css，这里只保留本页差异 */
.log-viewer {
  min-height: 160px;
}
.log-empty {
  color: #666;
}
</style>
