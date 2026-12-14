export type ChatAttachment = {
  id: string
  name: string
  size: number
}

export const suggestedQuestions = [
  'Khi nào cần điều chỉnh quy hoạch tỉnh?',
  'Điều chỉnh cục bộ khác điều chỉnh tổng thể thế nào?',
  'Tra cứu quy hoạch theo địa bàn bắt đầu từ đâu?',
] as const

const replies = [
  'Để tìm căn cứ cho câu này, mình sẽ xác định loại quy hoạch và thời điểm tra cứu, rồi tìm các điều khoản về điều kiện điều chỉnh. Khi nối API, bạn sẽ thấy số hiệu văn bản và đoạn trích ngay dưới câu trả lời.',
  'Với câu hỏi so sánh, phần tra cứu sẽ tìm căn cứ cho từng hình thức và trình bày theo phạm vi thay đổi, điều kiện và thủ tục. Đây là minh họa bố cục, chưa phải kết luận pháp lý.',
  'Khi nối dữ liệu thật, bạn có thể nêu tên tỉnh hoặc xã và thời điểm muốn tra cứu. Trợ lý sẽ xác nhận địa bàn trước nếu tên chưa đủ rõ.',
] as const

export function getMockReply(question: string, files: ChatAttachment[]) {
  const index = suggestedQuestions.findIndex((item) => item === question)
  const reply = replies[index] ?? (question
      ? 'Mình đã nhận câu hỏi. Bản thử chưa tra kho văn bản nên không thể đưa ra căn cứ thật. Bạn có thể chọn một câu gợi ý để xem luồng hỏi đáp.'
      : 'Tệp đã được thêm vào lượt chat thử. Chưa có bước đọc hoặc phân tích nội dung tệp.')
  return files.length > 0 && question
    ? reply + '\n\nTệp đính kèm chỉ được hiển thị trong giao diện, chưa được đọc hay tải lên.'
    : reply
}
