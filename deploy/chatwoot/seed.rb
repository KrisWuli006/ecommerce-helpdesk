# frozen_string_literal: true

# Run ONLY against the dedicated, local acceptance database. JSON on stdout
# contains a personal API token; the launcher captures it in memory, never logs it.
abort 'Not a local WeKnora lab' unless ActiveRecord::Base.connection.current_database == 'wk_support_lab' &&
                                      ENV['FRONTEND_URL'].to_s.start_with?('http://127.0.0.1:')
require 'json'
require 'securerandom'
account_name = 'WeKnora · 本机联调'
account = Account.find_or_create_by!(name: account_name) { |a| a.locale = 'zh_CN' if Account.locales.key?('zh_CN') }
Current.account = account
def local_agent(account, email, name)
  user = User.find_by(email: email)
  unless user
    pass = "Aa!7" + SecureRandom.hex(28)
    user = User.new(email: email, name: name, password: pass, password_confirmation: pass)
    user.skip_confirmation!
    user.save!
  end
  AccountUser.find_or_create_by!(account: account, user: user) { |au| au.role = :agent }
  user
end
agent = local_agent(account, 'support1@weknora.example', '林一然')
other = local_agent(account, 'support2@weknora.example', '何书宁')
channels = []
[
  ['outdoor', '青岚户外旗舰店', [
   ['林小满','买的防风外套有点大，想从 L 换成 M。只试穿了一次，怎么申请？寄回运费谁承担？',agent],
   ['南风','这款防风衣能防小雨吗？',agent],
   ['陈屿','我想查一下杭州的配送时效。',agent],
   ['小鹿在路上','请问有成衣胸围和衣长的数据吗？',nil],
   ['一舟','如何申请电子发票？',other],
   ['许晓雯','快递已经收到，谢谢！',agent]]],
  ['light', '栖木家居生活馆', [
   ['方雨','月白台灯买大了，还未通电。能换小一号吗？寄回运费怎么算？', agent],
   ['小森','灯罩有单独的保护包装吗？',nil]]]
].each do |slug,name,rows|
  inbox = account.inboxes.find_by(name: name)
  unless inbox
    channel = Channel::WebWidget.create!(account: account, website_url: ENV.fetch('FRONTEND_URL'),
                                         widget_color: '#306AF2', continuity_via_email: false,
                                         welcome_title: name, welcome_tagline: '本机测试窗口，请勿输入真实个人信息。')
    inbox = account.inboxes.create!(name: name, channel: channel, enable_auto_assignment: false)
  end
  ids = ([agent.id] + (slug == 'outdoor' ? [other.id] : [])) - inbox.inbox_members.pluck(:user_id)
  inbox.add_members(ids) if ids.any?
  rows.reverse_each do |display, question, owner|
    next if inbox.conversations.joins(:contact).where(contacts: {name: display}).exists?
    ci = ContactInboxWithContactBuilder.new(inbox: inbox, contact_attributes: {name: display}).perform
    thread = account.conversations.create!(inbox: inbox, contact: ci.contact, contact_inbox: ci, assignee: owner, status: :open)
    thread.messages.create!(account: account, inbox: inbox, sender: ci.contact, message_type: :incoming, content: question)
    if display == '南风'
      thread.messages.create!(account: account, inbox: inbox, sender: agent, message_type: :outgoing, private: true, content: 'WK_PRIVATE_CANARY')
    end
    thread.update!(status: :resolved) if display == '许晓雯'
  end
  channels << {id: slug, name: name, inbox_id: inbox.id, website_token: inbox.channel.website_token}
end
puts 'WK_SEED_JSON:' + JSON.generate({account_id: account.id, channels: channels,
  agents: [agent,other].map { |u| { id: u.id, token: u.access_token.token } }})
