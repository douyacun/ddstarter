declare namespace API {
  type Member = {
    id: number
    real_name: string
    nickname: string
    avatar: string
    gender: number
    birth: string
    phone_number: string
    email: string
    member_card_type: number
    industry_id: number
    occupation_id: number
    commute_duration: number
    recommend_id: number
    source_channel: number
    wechat_id: string
    wechat_name: string
    emergency_contact: string
    emergency_phone: string
    churned_time: string |undefined
    fitness_level: number
    cumulative_spending: number
    register_time: string
    effective_status: number
    status: number
    configure_status: number
    created_at: string
    updated_at: string
    password?: string
  }
}
