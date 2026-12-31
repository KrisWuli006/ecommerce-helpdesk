# frozen_string_literal: true

# Run via lab.py verify-mail on the dedicated, synthetic CE lab only.
# Exercise CE's fetch, MIME, dedupe and threading code. The IMAP transport
# returns fixture bytes; no mailbox credentials, remote host or SMTP calls.
require 'mail'
require 'securerandom'
abort 'Requires the local acceptance lab' unless ActiveRecord::Base.connection.current_database == 'wk_support_lab' &&
                                                ENV.fetch('FRONTEND_URL', '').match?(%r{\Ahttp://127\.0\.0\.1:\d+\z})

class SampleTransport
  Data = Struct.new(:seqno, :attr)
  attr_reader :bodies, :closed

  def initialize(samples)
    @samples = samples
    @bodies = 0
    @closed = false
  end

  def search(criteria)
    raise 'unexpected IMAP search' unless criteria.first == 'SINCE'

    (1..@samples.length).to_a
  end

  def fetch(numbers, selector)
    Array(numbers).map do |n|
      source = @samples.fetch(n - 1)
      case selector
      when 'BODY.PEEK[HEADER]'
        Data.new(n, { 'BODY[HEADER]' => source.split("\r\n\r\n", 2).first + "\r\n\r\n" })
      when 'BODY.PEEK[]'
        @bodies += 1
        Data.new(n, { 'BODY[]' => source })
      else
        raise 'unexpected message selector'
      end
    end
  end

  def logout; end
  def disconnect
    @closed = true
  end
  def disconnected?
    @closed
  end
end

def sample_mail(id, recipient, question, parent: nil, refs: nil, html: false)
  letter = Mail.new
  letter.from = 'Store Mail <forwarder@notification.example>'
  letter.reply_to = 'Sample Buyer <relay@buyer.example>'
  letter.to = recipient
  letter.message_id = "<#{id}>"
  letter.in_reply_to = "<#{parent}>" if parent
  letter.references = "<#{refs}>" if refs
  letter.subject = 'Question about an exchange'
  letter.date = Time.zone.now
  if html
    letter.text_part = Mail::Part.new do
      content_type 'text/plain; charset=UTF-8'
      body question
    end
    letter.html_part = Mail::Part.new do
      content_type 'text/html; charset=UTF-8'
      body "<p>#{question}</p>"
    end
  else
    letter.content_type = 'text/plain; charset=UTF-8'
    letter.body = question
  end
  letter.encoded
end

def ingest(channel, batch)
  transport = SampleTransport.new(batch)
  service = Imap::FetchEmailService.new(channel: channel, interval: 1)
  service.instance_variable_set(:@imap_client, transport)
  service.perform { |mail| Imap::ImapMailbox.new.process(mail, channel) }
  raise 'transport not closed' unless transport.closed

  transport.bodies
end

def verify!(ok, name)
  raise "failed: #{name}" unless ok

  puts "ISLE_MAIL_PASS:#{name}"
end

account = Account.find_by!(name: 'WeKnora · 本机联调')
Current.account = account
us, uk = %w[trail@support.example lamp@support.example].map do |address|
  channel = Channel::Email.find_by!(account: account, email: address)
  abort 'Expected isolated fixtures' if channel.imap_enabled || channel.smtp_enabled
  channel
end
seed = SecureRandom.hex(8)
keys = (0..4).map { |i| "isle-ingest-#{seed}-#{i}@messages.example" }
first = sample_mail(keys[0], us.email, 'Can I exchange this size?', html: true)
follow = sample_mail(keys[1], us.email, 'The tags are still attached.', parent: keys[0])
reference = sample_mail(keys[2], us.email, 'Who covers the return postage?', refs: keys[0])
separate = sample_mail(keys[3], us.email, 'Different question, same subject')
other = sample_mail(keys[0], uk.email, 'The lamp is unopened.')
foreign = sample_mail(keys[4], uk.email, 'Do I keep both boxes?', refs: keys[1])
ActiveRecord::Base.transaction do
  verify!(EmailChannelFinder.new(Mail.read_from_string(first)).perform&.id == us.id, 'US address selects only the US email channel')
  verify!(EmailChannelFinder.new(Mail.read_from_string(other)).perform&.id == uk.id, 'UK address selects only the UK email channel')
  verify!(ingest(us, [first, follow, reference, separate]) == 4, 'four headers yield four new MIME bodies')
  verify!(ingest(us, [first, follow, reference, separate]) == 0, 'repeat fetch skips duplicate Message-ID before reading bodies')
  initial = us.inbox.messages.find_by!(source_id: keys[0])
  verify!(initial.content.include?('exchange this size') && initial.content_type == 'incoming_email', 'multipart public question is readable')
  verify!(initial.conversation.contact.email == 'relay@buyer.example', 'Reply-To relay retained instead of forwarder')
  verify!(us.inbox.messages.find_by!(source_id: keys[1]).conversation_id == initial.conversation_id, 'In-Reply-To joins existing thread')
  verify!(us.inbox.messages.find_by!(source_id: keys[2]).conversation_id == initial.conversation_id, 'References joins existing thread')
  verify!(us.inbox.messages.find_by!(source_id: keys[3]).conversation_id != initial.conversation_id, 'same subject and sender without thread IDs stays separate')
  verify!(ingest(uk, [other, foreign]) == 2, 'identical Message-ID in another inbox does not lose the second store mail')
  verify!(uk.inbox.messages.find_by!(source_id: keys[0]).conversation_id != initial.conversation_id, 'identical Message-ID cannot join different stores')
  verify!(uk.inbox.messages.find_by!(source_id: keys[4]).conversation.inbox_id == uk.inbox.id, 'foreign reference remains in its own inbox')
  raise ActiveRecord::Rollback
end
verify!(!account.messages.where(source_id: keys).exists?, 'all transient messages rolled back')
