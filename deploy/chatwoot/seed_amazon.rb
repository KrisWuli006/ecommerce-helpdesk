# frozen_string_literal: true

# LOCAL FIXTURE ONLY: ingest synthetic MIME via the actual CE mailbox processor.
# No connection to an IMAP host, SMTP server, Amazon account or real customer.
abort 'Not the local lab' unless ActiveRecord::Base.connection.current_database == 'wk_support_lab' &&
                              ENV.fetch('FRONTEND_URL', '').match?(%r{\Ahttp://127\.0\.0\.1:\d+\z})
require 'json'

account = Account.find_by!(name: 'WeKnora · 本机联调')
Current.account = account
agent = account.users.find_by!(email: 'support1@weknora.example')
shops = [
  ['amz-us', '青岚户外 · 美国站', 'trail@support.example', [
    ['Casey M.', 'US jacket exchange · 000-0000000-0001001',
     'I tried on my jacket once. Can I exchange it for a smaller size? Who pays for return shipping?', 22, agent],
    ['River L.', 'Sizing question', 'Could you confirm the chest measurement and length for size M?', 5, nil]
  ]],
  ['amz-uk', '栖木家居 · 英国站', 'lamp@support.example', [
    ['Jamie S.', 'Desk lamp · first exchange',
     'Order 000-0000000-0002002. The lamp is unopened. Is collection included in the first exchange?', 15, agent],
    ['Alex R.', 'Packaging for return', 'Do I need to keep both the shade and base packaging?', 1, nil]
  ]]
]
result = []
shops.each do |id, title, address, rows|
  channel = Channel::Email.find_or_create_by!(account: account, email: address) do |email|
    email.imap_enabled = false
    email.smtp_enabled = false
    email.forward_to_email = "#{id}-local@inbound.example"
  end
  abort 'Unexpected email connection' if channel.imap_enabled || channel.smtp_enabled
  inbox = account.inboxes.find_or_create_by!(channel: channel) do |box|
    box.name = title
    box.enable_auto_assignment = false
    box.greeting_enabled = false
    box.csat_survey_enabled = false
  end
  missing = [agent.id] - inbox.inbox_members.pluck(:user_id)
  inbox.add_members(missing) if missing.any?
  rows.each_with_index do |(name, subject, question, age, assignee), pos|
    key = "isle-demo-#{id}-#{pos}@messages.example"
    next if inbox.messages.exists?(source_id: key)

    raw = Mail.new
    raw.from = "#{name} <guest-#{id}-#{pos}@buyer.example>"
    raw.to = address
    raw.subject = subject
    raw.message_id = "<#{key}>"
    raw.date = age.hours.ago
    raw.content_type = 'text/plain; charset=UTF-8'
    raw.body = question
    # Same Message-ID twice: a fetch overlap must not create a second message.
    2.times { Imap::ImapMailbox.new.process(Mail.read_from_string(raw.encoded), channel) }
    abort 'Mail fixture not deduplicated' unless inbox.messages.where(source_id: key).count == 1
    conversation = inbox.messages.find_by!(source_id: key).conversation
    conversation.update!(assignee: assignee, status: :open) if assignee
    # Set an internal waiting age only for a newly-created demo thread.
    conversation.update_columns(waiting_since: age.hours.ago)
  end
  result << { id: id, inbox_id: inbox.id, name: title, mailbox: address }
end
puts 'ISLE_AMAZON:' + JSON.generate({account: account.id, agent: agent.id, boxes: result})
