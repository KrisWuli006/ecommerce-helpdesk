# frozen_string_literal: true

# Idempotent upgrade of the bundled local fixture. Never touches shared, real accounts.
abort 'Not an isolated acceptance database' unless
  ActiveRecord::Base.connection.current_database == 'wk_support_lab' &&
  ENV['FRONTEND_URL'].to_s.start_with?('http://127.0.0.1:')

account = Account.find_by!(name: 'WeKnora · 本机联调')
Current.account = account
author = account.users.find_by!(email: 'support1@weknora.example')
{
  'outdoor-size' => '您好，方便告诉我您想了解的款式和尺码吗？我会为您核对成衣实测数据。',
  'outdoor-exchange' => '请问衣服是否只试穿过，吊牌和包装还在吗？我会根据实际情况帮您核对换货条件。',
  'light-package' => '请先保留灯具的外箱和防震包装。如果有破损，可以拍下外箱及商品的照片，方便我们核实。',
  'light-exchange' => '请问灯具是否已安装或通电？我先确认一下适用的退换服务。'
}.each do |code, body|
  account.canned_responses.find_or_create_by!(short_code: code) do |item|
    item.content = body
    item.created_by = author
    item.visibility = :shared
  end
end
