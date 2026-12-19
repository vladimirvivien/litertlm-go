package litertlm

import "github.com/jupiterrider/ffi"

// ffiTypeSizeT aliases the ffi type used for C `size_t`. On all supported
// platforms this is a 64-bit unsigned integer.
var ffiTypeSizeT = &ffi.TypeUint64

// Shared immutable FFI argument signatures reused across lazyFun bindings.
var (
	argsPtr                  = []*ffi.Type{&ffi.TypePointer}
	argsSint32               = []*ffi.Type{&ffi.TypeSint32}
	argsPtrDouble            = []*ffi.Type{&ffi.TypePointer, &ffi.TypeDouble}
	argsPtrFloat             = []*ffi.Type{&ffi.TypePointer, &ffi.TypeFloat}
	argsPtrPtr               = []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer}
	argsPtrSint32            = []*ffi.Type{&ffi.TypePointer, &ffi.TypeSint32}
	argsPtrUint8             = []*ffi.Type{&ffi.TypePointer, &ffi.TypeUint8}
	argsSint32Ptr            = []*ffi.Type{&ffi.TypeSint32, &ffi.TypePointer}
	argsPtrPtrPtr            = []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer}
	argsPtrPtrSizeT          = []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer, ffiTypeSizeT}
	argsPtrSint32Ptr         = []*ffi.Type{&ffi.TypePointer, &ffi.TypeSint32, &ffi.TypePointer}
	argsPtrSizeTPtr          = []*ffi.Type{&ffi.TypePointer, ffiTypeSizeT, &ffi.TypePointer}
	argsPtrUint8Ptr          = []*ffi.Type{&ffi.TypePointer, &ffi.TypeUint8, &ffi.TypePointer}
	argsPtrPtrSizeTPtr       = []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer, ffiTypeSizeT, &ffi.TypePointer}
	argsSint32PtrSizeTPtr    = []*ffi.Type{&ffi.TypeSint32, &ffi.TypePointer, ffiTypeSizeT, &ffi.TypePointer}
	argsPtrPtrPtrPtrPtr      = []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer}
	argsPtrPtrSizeTPtrPtr    = []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer, ffiTypeSizeT, &ffi.TypePointer, &ffi.TypePointer}
	argsPtrPtrSizeTUint8Ptr  = []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer, ffiTypeSizeT, &ffi.TypeUint8, &ffi.TypePointer}
	argsPtrSint32PtrSizeTPtr = []*ffi.Type{&ffi.TypePointer, &ffi.TypeSint32, &ffi.TypePointer, ffiTypeSizeT, &ffi.TypePointer}
	argsSint32PtrPtrPtrPtr   = []*ffi.Type{&ffi.TypeSint32, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer}
	argsPtrPtrPtrPtrPtrPtr   = []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer}
	argsPtrPtrPtrSizeTPtrPtr = []*ffi.Type{&ffi.TypePointer, &ffi.TypePointer, &ffi.TypePointer, ffiTypeSizeT, &ffi.TypePointer, &ffi.TypePointer}
)

// Every exported litert_lm_* function in the LiteRT-LM C API (1.0.0+) has a
// package-level *lazyFun declared here. Each one resolves its C symbol against
// libHandle on first call, returning StatusUnimplemented if the loaded
// library does not export it.

var (
	// ---- API Version & Error Reporter ----
	getLastErrorMessageFunc = &lazyFun{name: "litert_lm_get_last_error_message", ret: &ffi.TypePointer}
	clearLastErrorFunc      = &lazyFun{name: "litert_lm_clear_last_error", ret: &ffi.TypeVoid}

	// ---- Sampler Params ----
	samplerParamsCreateFunc         = &lazyFun{name: "litert_lm_sampler_params_create", ret: &ffi.TypeSint32, args: argsSint32Ptr}
	samplerParamsDeleteFunc         = &lazyFun{name: "litert_lm_sampler_params_delete", ret: &ffi.TypeVoid, args: argsPtr}
	samplerParamsSetTopKFunc        = &lazyFun{name: "litert_lm_sampler_params_set_top_k", ret: &ffi.TypeSint32, args: argsPtrSint32}
	samplerParamsSetTopPFunc        = &lazyFun{name: "litert_lm_sampler_params_set_top_p", ret: &ffi.TypeSint32, args: argsPtrFloat}
	samplerParamsSetTemperatureFunc = &lazyFun{name: "litert_lm_sampler_params_set_temperature", ret: &ffi.TypeSint32, args: argsPtrFloat}
	samplerParamsSetSeedFunc        = &lazyFun{name: "litert_lm_sampler_params_set_seed", ret: &ffi.TypeSint32, args: argsPtrSint32}

	// ---- Speculative Decoding Config ----
	speculativeDecodingConfigCreateFunc      = &lazyFun{name: "litert_lm_speculative_decoding_config_create", ret: &ffi.TypeSint32, args: argsPtr}
	speculativeDecodingConfigDeleteFunc      = &lazyFun{name: "litert_lm_speculative_decoding_config_delete", ret: &ffi.TypeVoid, args: argsPtr}
	speculativeDecodingConfigSetModeFunc     = &lazyFun{name: "litert_lm_speculative_decoding_config_set_mode", ret: &ffi.TypeSint32, args: argsPtrSint32}
	speculativeDecodingConfigSetLenienceFunc = &lazyFun{name: "litert_lm_speculative_decoding_config_set_lenience", ret: &ffi.TypeSint32, args: argsPtrFloat}

	// ---- Logit Penalty & Thinking Configs ----
	repetitionPenaltyConfigCreateFunc               = &lazyFun{name: "litert_lm_repetition_penalty_config_create", ret: &ffi.TypeSint32, args: argsPtr}
	repetitionPenaltyConfigDeleteFunc               = &lazyFun{name: "litert_lm_repetition_penalty_config_delete", ret: &ffi.TypeVoid, args: argsPtr}
	repetitionPenaltyConfigSetRepetitionPenaltyFunc = &lazyFun{name: "litert_lm_repetition_penalty_config_set_repetition_penalty", ret: &ffi.TypeSint32, args: argsPtrFloat}
	repetitionPenaltyConfigSetPresencePenaltyFunc   = &lazyFun{name: "litert_lm_repetition_penalty_config_set_presence_penalty", ret: &ffi.TypeSint32, args: argsPtrFloat}
	repetitionPenaltyConfigSetFrequencyPenaltyFunc  = &lazyFun{name: "litert_lm_repetition_penalty_config_set_frequency_penalty", ret: &ffi.TypeSint32, args: argsPtrFloat}
	repetitionPenaltyConfigSetWindowSizeFunc        = &lazyFun{name: "litert_lm_repetition_penalty_config_set_window_size", ret: &ffi.TypeSint32, args: argsPtrSint32}

	noRepeatNgramConfigCreateFunc               = &lazyFun{name: "litert_lm_no_repeat_ngram_config_create", ret: &ffi.TypeSint32, args: argsPtr}
	noRepeatNgramConfigDeleteFunc               = &lazyFun{name: "litert_lm_no_repeat_ngram_config_delete", ret: &ffi.TypeVoid, args: argsPtr}
	noRepeatNgramConfigSetNoRepeatNgramSizeFunc = &lazyFun{name: "litert_lm_no_repeat_ngram_config_set_no_repeat_ngram_size", ret: &ffi.TypeSint32, args: argsPtrSint32}
	noRepeatNgramConfigSetWindowSizeFunc        = &lazyFun{name: "litert_lm_no_repeat_ngram_config_set_window_size", ret: &ffi.TypeSint32, args: argsPtrSint32}

	suppressTokensConfigCreateFunc            = &lazyFun{name: "litert_lm_suppress_tokens_config_create", ret: &ffi.TypeSint32, args: argsPtr}
	suppressTokensConfigDeleteFunc            = &lazyFun{name: "litert_lm_suppress_tokens_config_delete", ret: &ffi.TypeVoid, args: argsPtr}
	suppressTokensConfigSetSuppressTokensFunc = &lazyFun{name: "litert_lm_suppress_tokens_config_set_suppress_tokens", ret: &ffi.TypeSint32, args: argsPtrPtrSizeT}

	thinkingConfigCreateFunc                 = &lazyFun{name: "litert_lm_thinking_config_create", ret: &ffi.TypeSint32, args: argsPtr}
	thinkingConfigDeleteFunc                 = &lazyFun{name: "litert_lm_thinking_config_delete", ret: &ffi.TypeVoid, args: argsPtr}
	thinkingConfigSetEnableThinkingFunc      = &lazyFun{name: "litert_lm_thinking_config_set_enable_thinking", ret: &ffi.TypeSint32, args: argsPtrUint8}
	thinkingConfigSetThinkingTokenBudgetFunc = &lazyFun{name: "litert_lm_thinking_config_set_thinking_token_budget", ret: &ffi.TypeSint32, args: argsPtrSint32}

	// ---- Session config ----
	sessionConfigCreateFunc                       = &lazyFun{name: "litert_lm_session_config_create", ret: &ffi.TypeSint32, args: argsPtr}
	sessionConfigSetMaxOutputTokensFunc           = &lazyFun{name: "litert_lm_session_config_set_max_output_tokens", ret: &ffi.TypeSint32, args: argsPtrSint32}
	sessionConfigSetSamplerParamsFunc             = &lazyFun{name: "litert_lm_session_config_set_sampler_params", ret: &ffi.TypeSint32, args: argsPtrPtr}
	sessionConfigSetApplyPromptTemplateFunc       = &lazyFun{name: "litert_lm_session_config_set_apply_prompt_template", ret: &ffi.TypeSint32, args: argsPtrUint8}
	sessionConfigSetLoraPathFunc                  = &lazyFun{name: "litert_lm_session_config_set_lora_path", ret: &ffi.TypeSint32, args: argsPtrPtr}
	sessionConfigSetAudioLoraPathFunc             = &lazyFun{name: "litert_lm_session_config_set_audio_lora_path", ret: &ffi.TypeSint32, args: argsPtrPtr}
	sessionConfigSetSpeculativeDecodingConfigFunc = &lazyFun{name: "litert_lm_session_config_set_speculative_decoding_config", ret: &ffi.TypeSint32, args: argsPtrPtr}
	sessionConfigDeleteFunc                       = &lazyFun{name: "litert_lm_session_config_delete", ret: &ffi.TypeVoid, args: argsPtr}

	// ---- Conversation config ----
	conversationConfigCreateFunc                             = &lazyFun{name: "litert_lm_conversation_config_create", ret: &ffi.TypeSint32, args: argsPtr}
	conversationConfigSetSessionConfigFunc                   = &lazyFun{name: "litert_lm_conversation_config_set_session_config", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationConfigSetSystemMessageFunc                   = &lazyFun{name: "litert_lm_conversation_config_set_system_message", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationConfigSetToolsFunc                           = &lazyFun{name: "litert_lm_conversation_config_set_tools", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationConfigSetMessagesFunc                        = &lazyFun{name: "litert_lm_conversation_config_set_messages", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationConfigSetEnableConstrainedDecodingFunc       = &lazyFun{name: "litert_lm_conversation_config_set_enable_constrained_decoding", ret: &ffi.TypeSint32, args: argsPtrUint8}
	conversationConfigSetExtraContextFunc                    = &lazyFun{name: "litert_lm_conversation_config_set_extra_context", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationConfigSetFilterChannelContentFromKVCacheFunc = &lazyFun{name: "litert_lm_conversation_config_set_filter_channel_content_from_kv_cache", ret: &ffi.TypeSint32, args: argsPtrUint8}
	conversationConfigSetStreamToolCallsFunc                 = &lazyFun{name: "litert_lm_conversation_config_set_stream_tool_calls", ret: &ffi.TypeSint32, args: argsPtrUint8Ptr}
	conversationConfigSetPromptTemplateFunc                  = &lazyFun{name: "litert_lm_conversation_config_set_prompt_template", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationConfigSetConstraintProviderFunc              = &lazyFun{name: "litert_lm_conversation_config_set_constraint_provider", ret: &ffi.TypeSint32, args: argsPtrSint32}
	conversationConfigSetThinkingConfigFunc                  = &lazyFun{name: "litert_lm_conversation_config_set_thinking_config", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationConfigDeleteFunc                             = &lazyFun{name: "litert_lm_conversation_config_delete", ret: &ffi.TypeVoid, args: argsPtr}

	// ---- ConversationOptionalArgs ----
	conversationOptionalArgsCreateFunc                     = &lazyFun{name: "litert_lm_conversation_optional_args_create", ret: &ffi.TypeSint32, args: argsPtr}
	conversationOptionalArgsDeleteFunc                     = &lazyFun{name: "litert_lm_conversation_optional_args_delete", ret: &ffi.TypeVoid, args: argsPtr}
	conversationOptionalArgsSetVisualTokenBudgetFunc       = &lazyFun{name: "litert_lm_conversation_optional_args_set_visual_token_budget", ret: &ffi.TypeSint32, args: argsPtrSint32}
	conversationOptionalArgsSetMaxOutputTokensFunc         = &lazyFun{name: "litert_lm_conversation_optional_args_set_max_output_tokens", ret: &ffi.TypeSint32, args: argsPtrSint32}
	conversationOptionalArgsSetRepetitionPenaltyConfigFunc = &lazyFun{name: "litert_lm_conversation_optional_args_set_repetition_penalty_config", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationOptionalArgsSetNoRepeatNgramConfigFunc     = &lazyFun{name: "litert_lm_conversation_optional_args_set_no_repeat_ngram_config", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationOptionalArgsSetSuppressTokensConfigFunc    = &lazyFun{name: "litert_lm_conversation_optional_args_set_suppress_tokens_config", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationOptionalArgsSetThinkingConfigFunc          = &lazyFun{name: "litert_lm_conversation_optional_args_set_thinking_config", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationOptionalArgsSetConstraintFunc              = &lazyFun{name: "litert_lm_conversation_optional_args_set_constraint", ret: &ffi.TypeSint32, args: argsPtrSint32Ptr}
	conversationOptionalArgsSetToolChoiceFunc              = &lazyFun{name: "litert_lm_conversation_optional_args_set_tool_choice", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationOptionalArgsSetHasPendingMessageFunc       = &lazyFun{name: "litert_lm_conversation_optional_args_set_has_pending_message", ret: &ffi.TypeSint32, args: argsPtrUint8}

	// ---- Logging ----
	setMinLogLevelFunc = &lazyFun{name: "litert_lm_set_min_log_level", ret: &ffi.TypeSint32, args: argsSint32}

	// ---- Engine settings ----
	engineSettingsCreateFunc                          = &lazyFun{name: "litert_lm_engine_settings_create", ret: &ffi.TypeSint32, args: argsPtrPtrPtrPtrPtr}
	engineSettingsDeleteFunc                          = &lazyFun{name: "litert_lm_engine_settings_delete", ret: &ffi.TypeVoid, args: argsPtr}
	engineSettingsSetMaxNumTokensFunc                 = &lazyFun{name: "litert_lm_engine_settings_set_max_num_tokens", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetParallelFileSectionLoadingFunc   = &lazyFun{name: "litert_lm_engine_settings_set_parallel_file_section_loading", ret: &ffi.TypeSint32, args: argsPtrUint8}
	engineSettingsSetCacheDirFunc                     = &lazyFun{name: "litert_lm_engine_settings_set_cache_dir", ret: &ffi.TypeSint32, args: argsPtrPtr}
	engineSettingsSetActivationDataTypeFunc           = &lazyFun{name: "litert_lm_engine_settings_set_activation_data_type", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetPrefillChunkSizeFunc             = &lazyFun{name: "litert_lm_engine_settings_set_prefill_chunk_size", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsEnableBenchmarkFunc                 = &lazyFun{name: "litert_lm_engine_settings_enable_benchmark", ret: &ffi.TypeSint32, args: argsPtr}
	engineSettingsSetNumPrefillTokensFunc             = &lazyFun{name: "litert_lm_engine_settings_set_num_prefill_tokens", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetNumDecodeTokensFunc              = &lazyFun{name: "litert_lm_engine_settings_set_num_decode_tokens", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetEnableSpeculativeDecodingFunc    = &lazyFun{name: "litert_lm_engine_settings_set_enable_speculative_decoding", ret: &ffi.TypeSint32, args: argsPtrUint8}
	engineSettingsSetMaxNumImagesFunc                 = &lazyFun{name: "litert_lm_engine_settings_set_max_num_images", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetLitertDispatchLibDirFunc         = &lazyFun{name: "litert_lm_engine_settings_set_litert_dispatch_lib_dir", ret: &ffi.TypeSint32, args: argsPtrPtr}
	engineSettingsCreateFromRawFileDescriptorFunc     = &lazyFun{name: "litert_lm_engine_settings_create_from_raw_file_descriptor", ret: &ffi.TypeSint32, args: argsSint32PtrPtrPtrPtr}
	engineSettingsSetNumThreadsFunc                   = &lazyFun{name: "litert_lm_engine_settings_set_num_threads", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetAudioNumThreadsFunc              = &lazyFun{name: "litert_lm_engine_settings_set_audio_num_threads", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetLoraRankFunc                     = &lazyFun{name: "litert_lm_engine_settings_set_lora_rank", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetSupportedLoraRanksFunc           = &lazyFun{name: "litert_lm_engine_settings_set_supported_lora_ranks", ret: &ffi.TypeSint32, args: argsPtrPtrSizeT}
	engineSettingsSetAudioLoraRankFunc                = &lazyFun{name: "litert_lm_engine_settings_set_audio_lora_rank", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetSupportedAudioLoraRanksFunc      = &lazyFun{name: "litert_lm_engine_settings_set_supported_audio_lora_ranks", ret: &ffi.TypeSint32, args: argsPtrPtrSizeT}
	engineSettingsSetEnableYnnpackFunc                = &lazyFun{name: "litert_lm_engine_settings_set_enable_ynnpack", ret: &ffi.TypeSint32, args: argsPtrUint8}
	engineSettingsSetMaxVisionTokensPerImageFunc      = &lazyFun{name: "litert_lm_engine_settings_set_max_vision_tokens_per_image", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetSpeculativeDecodingConfigFunc    = &lazyFun{name: "litert_lm_engine_settings_set_speculative_decoding_config", ret: &ffi.TypeSint32, args: argsPtrPtr}
	engineSettingsSetGpuEnableMetalResidencySetFunc   = &lazyFun{name: "litert_lm_engine_settings_set_gpu_enable_metal_residency_set", ret: &ffi.TypeSint32, args: argsPtrUint8}
	engineSettingsSetGpuDecodeStepsPerSyncFunc        = &lazyFun{name: "litert_lm_engine_settings_set_gpu_decode_steps_per_sync", ret: &ffi.TypeSint32, args: argsPtrSint32}
	engineSettingsSetGpuWaitForWeightUploadsFunc      = &lazyFun{name: "litert_lm_engine_settings_set_gpu_wait_for_weight_uploads", ret: &ffi.TypeSint32, args: argsPtrUint8}
	engineSettingsSetUseRingbuffersLocalAttentionFunc = &lazyFun{name: "litert_lm_engine_settings_set_use_ringbuffers_local_attention", ret: &ffi.TypeSint32, args: argsPtrUint8}
	engineSettingsSetSingleThreadedExecutionFunc      = &lazyFun{name: "litert_lm_engine_settings_set_single_threaded_execution", ret: &ffi.TypeSint32, args: argsPtrUint8}
	engineSettingsSetSelectedSignaturesFunc           = &lazyFun{name: "litert_lm_engine_settings_set_selected_signatures", ret: &ffi.TypeSint32, args: argsPtrPtrSizeT}

	// ---- Engine ----
	engineCreateFunc        = &lazyFun{name: "litert_lm_engine_create", ret: &ffi.TypeSint32, args: argsPtrPtr}
	engineDeleteFunc        = &lazyFun{name: "litert_lm_engine_delete", ret: &ffi.TypeVoid, args: argsPtr}
	engineCreateSessionFunc = &lazyFun{name: "litert_lm_engine_create_session", ret: &ffi.TypeSint32, args: argsPtrPtrPtr}

	// ---- Input Data ----
	inputDataCreateFunc = &lazyFun{name: "litert_lm_input_data_create", ret: &ffi.TypeSint32, args: argsSint32PtrSizeTPtr}
	inputDataDeleteFunc = &lazyFun{name: "litert_lm_input_data_delete", ret: &ffi.TypeVoid, args: argsPtr}

	// ---- Session ----
	sessionDeleteFunc                = &lazyFun{name: "litert_lm_session_delete", ret: &ffi.TypeVoid, args: argsPtr}
	sessionGenerateContentFunc       = &lazyFun{name: "litert_lm_session_generate_content", ret: &ffi.TypeSint32, args: argsPtrPtrSizeTPtr}
	sessionGenerateContentStreamFunc = &lazyFun{name: "litert_lm_session_generate_content_stream", ret: &ffi.TypeSint32, args: argsPtrPtrSizeTPtrPtr}
	sessionGetBenchmarkInfoFunc      = &lazyFun{name: "litert_lm_session_get_benchmark_info", ret: &ffi.TypeSint32, args: argsPtrPtr}
	sessionCancelProcessFunc         = &lazyFun{name: "litert_lm_session_cancel_process", ret: &ffi.TypeSint32, args: argsPtr}
	sessionRunPrefillFunc            = &lazyFun{name: "litert_lm_session_run_prefill", ret: &ffi.TypeSint32, args: argsPtrPtrSizeT}
	sessionRunDecodeFunc             = &lazyFun{name: "litert_lm_session_run_decode", ret: &ffi.TypeSint32, args: argsPtrPtr}
	sessionRunDecodeAsyncFunc        = &lazyFun{name: "litert_lm_session_run_decode_async", ret: &ffi.TypeSint32, args: argsPtrPtrPtr}
	sessionCloneFunc                 = &lazyFun{name: "litert_lm_session_clone", ret: &ffi.TypeSint32, args: argsPtrPtr}
	sessionSaveCheckpointFunc        = &lazyFun{name: "litert_lm_session_save_checkpoint", ret: &ffi.TypeSint32, args: argsPtrPtr}
	sessionRewindToCheckpointFunc    = &lazyFun{name: "litert_lm_session_rewind_to_checkpoint", ret: &ffi.TypeSint32, args: argsPtrPtr}
	sessionRewindToStepFunc          = &lazyFun{name: "litert_lm_session_rewind_to_step", ret: &ffi.TypeSint32, args: argsPtrSint32}
	sessionRunTextScoringFunc        = &lazyFun{name: "litert_lm_session_run_text_scoring", ret: &ffi.TypeSint32, args: argsPtrPtrSizeTUint8Ptr}

	// ---- Stream Chunk ----
	streamChunkGetTextFunc              = &lazyFun{name: "litert_lm_stream_chunk_get_text", ret: &ffi.TypeSint32, args: argsPtrPtr}
	streamChunkIsFinalFunc              = &lazyFun{name: "litert_lm_stream_chunk_is_final", ret: &ffi.TypeSint32, args: argsPtrPtr}
	streamChunkGetErrorFunc             = &lazyFun{name: "litert_lm_stream_chunk_get_error", ret: &ffi.TypeSint32, args: argsPtrPtr}
	streamChunkGetStatusCodeFunc        = &lazyFun{name: "litert_lm_stream_chunk_get_status_code", ret: &ffi.TypeSint32, args: argsPtrPtr}
	streamChunkGetFinishReasonFunc      = &lazyFun{name: "litert_lm_stream_chunk_get_finish_reason", ret: &ffi.TypeSint32, args: argsPtrPtr}
	streamChunkGetExecutorStatsJSONFunc = &lazyFun{name: "litert_lm_stream_chunk_get_executor_stats_json", ret: &ffi.TypeSint32, args: argsPtrPtr}

	// ---- Responses ----
	responsesDeleteFunc              = &lazyFun{name: "litert_lm_responses_delete", ret: &ffi.TypeVoid, args: argsPtr}
	responsesGetNumCandidatesFunc    = &lazyFun{name: "litert_lm_responses_get_num_candidates", ret: &ffi.TypeSint32, args: argsPtrPtr}
	responsesGetResponseTextAtFunc   = &lazyFun{name: "litert_lm_responses_get_response_text_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	responsesHasScoreAtFunc          = &lazyFun{name: "litert_lm_responses_has_score_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	responsesGetScoreAtFunc          = &lazyFun{name: "litert_lm_responses_get_score_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	responsesHasTokenLengthAtFunc    = &lazyFun{name: "litert_lm_responses_has_token_length_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	responsesHasTokenScoresAtFunc    = &lazyFun{name: "litert_lm_responses_has_token_scores_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	responsesGetNumTokenScoresAtFunc = &lazyFun{name: "litert_lm_responses_get_num_token_scores_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	responsesGetTokenScoresAtFunc    = &lazyFun{name: "litert_lm_responses_get_token_scores_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	responsesGetTokenLengthAtFunc    = &lazyFun{name: "litert_lm_responses_get_token_length_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}

	// ---- Benchmark info ----
	benchmarkInfoDeleteFunc                          = &lazyFun{name: "litert_lm_benchmark_info_delete", ret: &ffi.TypeVoid, args: argsPtr}
	benchmarkInfoGetTimeToFirstTokenFunc             = &lazyFun{name: "litert_lm_benchmark_info_get_time_to_first_token", ret: &ffi.TypeSint32, args: argsPtrPtr}
	benchmarkInfoGetTotalInitTimeInSecondFunc        = &lazyFun{name: "litert_lm_benchmark_info_get_total_init_time_in_second", ret: &ffi.TypeSint32, args: argsPtrPtr}
	benchmarkInfoGetInitToFirstTokenTimeInSecondFunc = &lazyFun{name: "litert_lm_benchmark_info_get_init_to_first_token_time_in_second", ret: &ffi.TypeSint32, args: argsPtrPtr}
	benchmarkInfoGetNumPrefillTurnsFunc              = &lazyFun{name: "litert_lm_benchmark_info_get_num_prefill_turns", ret: &ffi.TypeSint32, args: argsPtrPtr}
	benchmarkInfoGetNumDecodeTurnsFunc               = &lazyFun{name: "litert_lm_benchmark_info_get_num_decode_turns", ret: &ffi.TypeSint32, args: argsPtrPtr}
	benchmarkInfoGetPrefillTokenCountAtFunc          = &lazyFun{name: "litert_lm_benchmark_info_get_prefill_token_count_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	benchmarkInfoGetDecodeTokenCountAtFunc           = &lazyFun{name: "litert_lm_benchmark_info_get_decode_token_count_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	benchmarkInfoGetPrefillTokensPerSecAtFunc        = &lazyFun{name: "litert_lm_benchmark_info_get_prefill_tokens_per_sec_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	benchmarkInfoGetDecodeTokensPerSecAtFunc         = &lazyFun{name: "litert_lm_benchmark_info_get_decode_tokens_per_sec_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	benchmarkInfoGetMaxNumTokensFunc                 = &lazyFun{name: "litert_lm_benchmark_info_get_max_num_tokens", ret: &ffi.TypeSint32, args: argsPtrPtr}

	// ---- Conversation ----
	conversationCreateFunc                = &lazyFun{name: "litert_lm_conversation_create", ret: &ffi.TypeSint32, args: argsPtrPtrPtr}
	conversationDeleteFunc                = &lazyFun{name: "litert_lm_conversation_delete", ret: &ffi.TypeVoid, args: argsPtr}
	conversationCloneFunc                 = &lazyFun{name: "litert_lm_conversation_clone", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationSendMessageFunc           = &lazyFun{name: "litert_lm_conversation_send_message", ret: &ffi.TypeSint32, args: argsPtrPtrPtrPtrPtr}
	conversationSendMessageStreamFunc     = &lazyFun{name: "litert_lm_conversation_send_message_stream", ret: &ffi.TypeSint32, args: argsPtrPtrPtrPtrPtrPtr}
	conversationCancelProcessFunc         = &lazyFun{name: "litert_lm_conversation_cancel_process", ret: &ffi.TypeSint32, args: argsPtr}
	conversationWaitUntilDoneFunc         = &lazyFun{name: "litert_lm_conversation_wait_until_done", ret: &ffi.TypeSint32, args: argsPtr}
	conversationRenderMessageToStringFunc = &lazyFun{name: "litert_lm_conversation_render_message_to_string", ret: &ffi.TypeSint32, args: argsPtrPtrPtr}
	conversationRenderPrefaceToStringFunc = &lazyFun{name: "litert_lm_conversation_render_preface_to_string", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationGetBenchmarkInfoFunc      = &lazyFun{name: "litert_lm_conversation_get_benchmark_info", ret: &ffi.TypeSint32, args: argsPtrPtr}
	conversationGetTokenCountFunc         = &lazyFun{name: "litert_lm_conversation_get_token_count", ret: &ffi.TypeSint32, args: argsPtrPtr}

	// ---- JSON response ----
	jsonResponseDeleteFunc    = &lazyFun{name: "litert_lm_json_response_delete", ret: &ffi.TypeVoid, args: argsPtr}
	jsonResponseGetStringFunc = &lazyFun{name: "litert_lm_json_response_get_string", ret: &ffi.TypeSint32, args: argsPtrPtr}

	// ---- Tokenizer ----
	engineTokenizeFunc             = &lazyFun{name: "litert_lm_engine_tokenize", ret: &ffi.TypeSint32, args: argsPtrPtrPtr}
	tokenizeResultDeleteFunc       = &lazyFun{name: "litert_lm_tokenize_result_delete", ret: &ffi.TypeVoid, args: argsPtr}
	tokenizeResultGetTokensFunc    = &lazyFun{name: "litert_lm_tokenize_result_get_tokens", ret: &ffi.TypeSint32, args: argsPtrPtr}
	tokenizeResultGetNumTokensFunc = &lazyFun{name: "litert_lm_tokenize_result_get_num_tokens", ret: &ffi.TypeSint32, args: argsPtrPtr}
	engineDetokenizeFunc           = &lazyFun{name: "litert_lm_engine_detokenize", ret: &ffi.TypeSint32, args: argsPtrPtrSizeTPtr}
	detokenizeResultDeleteFunc     = &lazyFun{name: "litert_lm_detokenize_result_delete", ret: &ffi.TypeVoid, args: argsPtr}
	detokenizeResultGetStringFunc  = &lazyFun{name: "litert_lm_detokenize_result_get_string", ret: &ffi.TypeSint32, args: argsPtrPtr}

	// ---- Token unions / start+stop tokens ----
	engineGetStartTokenFunc     = &lazyFun{name: "litert_lm_engine_get_start_token", ret: &ffi.TypeSint32, args: argsPtrPtr}
	engineGetStopTokensFunc     = &lazyFun{name: "litert_lm_engine_get_stop_tokens", ret: &ffi.TypeSint32, args: argsPtrPtr}
	tokenUnionDeleteFunc        = &lazyFun{name: "litert_lm_token_union_delete", ret: &ffi.TypeVoid, args: argsPtr}
	tokenUnionGetTypeFunc       = &lazyFun{name: "litert_lm_token_union_get_type", ret: &ffi.TypeSint32, args: argsPtrPtr}
	tokenUnionGetStringFunc     = &lazyFun{name: "litert_lm_token_union_get_string", ret: &ffi.TypeSint32, args: argsPtrPtr}
	tokenUnionGetIdsFunc        = &lazyFun{name: "litert_lm_token_union_get_ids", ret: &ffi.TypeSint32, args: argsPtrPtrPtr}
	tokenUnionsDeleteFunc       = &lazyFun{name: "litert_lm_token_unions_delete", ret: &ffi.TypeVoid, args: argsPtr}
	tokenUnionsGetNumTokensFunc = &lazyFun{name: "litert_lm_token_unions_get_num_tokens", ret: &ffi.TypeSint32, args: argsPtrPtr}
	tokenUnionsGetTokenAtFunc   = &lazyFun{name: "litert_lm_token_unions_get_token_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}

	// ---- Model capabilities / LoadedFile ----
	loadedFileCreateFunc                        = &lazyFun{name: "litert_lm_loaded_file_create", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileDeleteFunc                        = &lazyFun{name: "litert_lm_loaded_file_delete", ret: &ffi.TypeVoid, args: argsPtr}
	loadedFileHasSpeculativeDecodingSupportFunc = &lazyFun{name: "litert_lm_loaded_file_has_speculative_decoding_support", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileSupportsThinkingFunc              = &lazyFun{name: "litert_lm_loaded_file_supports_thinking", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileSupportsFunctionCallingFunc       = &lazyFun{name: "litert_lm_loaded_file_supports_function_calling", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileSamplerTypeFunc                   = &lazyFun{name: "litert_lm_loaded_file_sampler_type", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileSamplerTemperatureFunc            = &lazyFun{name: "litert_lm_loaded_file_sampler_temperature", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileSamplerTopKFunc                   = &lazyFun{name: "litert_lm_loaded_file_sampler_top_k", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileSamplerTopPFunc                   = &lazyFun{name: "litert_lm_loaded_file_sampler_top_p", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileSupportsInputModalityFunc         = &lazyFun{name: "litert_lm_loaded_file_supports_input_modality", ret: &ffi.TypeSint32, args: argsPtrSint32Ptr}
	loadedFileMaxVisionTokenBudgetFunc          = &lazyFun{name: "litert_lm_loaded_file_max_vision_token_budget", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileMaxContextTokensFunc              = &lazyFun{name: "litert_lm_loaded_file_max_context_tokens", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileIsDynamicContextFunc              = &lazyFun{name: "litert_lm_loaded_file_is_dynamic_context", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileVisionSignatureSelectionFunc      = &lazyFun{name: "litert_lm_loaded_file_vision_signature_selection", ret: &ffi.TypeSint32, args: argsPtrPtrSizeTPtr}
	loadedFileModalitySupportedBackendsFunc     = &lazyFun{name: "litert_lm_loaded_file_modality_supported_backends", ret: &ffi.TypeSint32, args: argsPtrSint32PtrSizeTPtr}
	loadedFileModalityNpuBrandFunc              = &lazyFun{name: "litert_lm_loaded_file_modality_npu_brand", ret: &ffi.TypeSint32, args: argsPtrSint32Ptr}
	loadedFileModalitySocNameFunc               = &lazyFun{name: "litert_lm_loaded_file_modality_soc_name", ret: &ffi.TypeSint32, args: argsPtrSint32Ptr}
	loadedFileMinRuntimeVersionFunc             = &lazyFun{name: "litert_lm_loaded_file_min_runtime_version", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileModelTypeFunc                     = &lazyFun{name: "litert_lm_loaded_file_model_type", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileEmbeddingDimensionFunc            = &lazyFun{name: "litert_lm_loaded_file_embedding_dimension", ret: &ffi.TypeSint32, args: argsPtrPtr}
	loadedFileEmbeddingSignatureSelectionFunc   = &lazyFun{name: "litert_lm_loaded_file_embedding_signature_selection", ret: &ffi.TypeSint32, args: argsPtrPtrSizeTPtr}

	// ---- Embedding Engine Settings ----
	embeddingEngineSettingsCreateFunc                        = &lazyFun{name: "litert_lm_embedding_engine_settings_create", ret: &ffi.TypeSint32, args: argsPtrPtrPtrPtrPtr}
	embeddingEngineSettingsDeleteFunc                        = &lazyFun{name: "litert_lm_embedding_engine_settings_delete", ret: &ffi.TypeVoid, args: argsPtr}
	embeddingEngineSettingsSetNumThreadsFunc                 = &lazyFun{name: "litert_lm_embedding_engine_settings_set_num_threads", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingEngineSettingsSetAudioNumThreadsFunc            = &lazyFun{name: "litert_lm_embedding_engine_settings_set_audio_num_threads", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingEngineSettingsSetCacheDirFunc                   = &lazyFun{name: "litert_lm_embedding_engine_settings_set_cache_dir", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingEngineSettingsSetLitertDispatchLibDirFunc       = &lazyFun{name: "litert_lm_embedding_engine_settings_set_litert_dispatch_lib_dir", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingEngineSettingsSetVisionLitertDispatchLibDirFunc = &lazyFun{name: "litert_lm_embedding_engine_settings_set_vision_litert_dispatch_lib_dir", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingEngineSettingsSetAudioLitertDispatchLibDirFunc  = &lazyFun{name: "litert_lm_embedding_engine_settings_set_audio_litert_dispatch_lib_dir", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingEngineSettingsSetMaxInputLengthFunc             = &lazyFun{name: "litert_lm_embedding_engine_settings_set_max_input_length", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingEngineSettingsSetMinInputLengthFunc             = &lazyFun{name: "litert_lm_embedding_engine_settings_set_min_input_length", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingEngineSettingsSetVisionTokensPerImageFunc       = &lazyFun{name: "litert_lm_embedding_engine_settings_set_vision_tokens_per_image", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingEngineSettingsSetMinVisionTokensPerImageFunc    = &lazyFun{name: "litert_lm_embedding_engine_settings_set_min_vision_tokens_per_image", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingEngineSettingsSetActivationDataTypeFunc         = &lazyFun{name: "litert_lm_embedding_engine_settings_set_activation_data_type", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingEngineSettingsSetAppleCoreAIComputeUnitFunc     = &lazyFun{name: "litert_lm_embedding_engine_settings_set_apple_coreai_compute_unit", ret: &ffi.TypeSint32, args: argsPtrPtr}

	// ---- Embedding Options ----
	embeddingOptionsCreateFunc                   = &lazyFun{name: "litert_lm_embedding_options_create", ret: &ffi.TypeSint32, args: argsPtr}
	embeddingOptionsDeleteFunc                   = &lazyFun{name: "litert_lm_embedding_options_delete", ret: &ffi.TypeVoid, args: argsPtr}
	embeddingOptionsSetNormalizeFunc             = &lazyFun{name: "litert_lm_embedding_options_set_normalize", ret: &ffi.TypeSint32, args: argsPtrUint8}
	embeddingOptionsGetNormalizeFunc             = &lazyFun{name: "litert_lm_embedding_options_get_normalize", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingOptionsSetInsertSpecialTokensFunc   = &lazyFun{name: "litert_lm_embedding_options_set_insert_special_tokens", ret: &ffi.TypeSint32, args: argsPtrUint8}
	embeddingOptionsGetInsertSpecialTokensFunc   = &lazyFun{name: "litert_lm_embedding_options_get_insert_special_tokens", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingOptionsSetInputOverflowStrategyFunc = &lazyFun{name: "litert_lm_embedding_options_set_input_overflow_strategy", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingOptionsGetInputOverflowStrategyFunc = &lazyFun{name: "litert_lm_embedding_options_get_input_overflow_strategy", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingOptionsSetOutputSizeFunc            = &lazyFun{name: "litert_lm_embedding_options_set_output_size", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingOptionsGetOutputSizeFunc            = &lazyFun{name: "litert_lm_embedding_options_get_output_size", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingOptionsSetVisionTokensPerImageFunc  = &lazyFun{name: "litert_lm_embedding_options_set_vision_tokens_per_image", ret: &ffi.TypeSint32, args: argsPtrSint32}
	embeddingOptionsGetVisionTokensPerImageFunc  = &lazyFun{name: "litert_lm_embedding_options_get_vision_tokens_per_image", ret: &ffi.TypeSint32, args: argsPtrPtr}

	// ---- Embedding Response & Responses ----
	embeddingResponseDeleteFunc    = &lazyFun{name: "litert_lm_embedding_response_delete", ret: &ffi.TypeVoid, args: argsPtr}
	embeddingResponseGetSizeFunc   = &lazyFun{name: "litert_lm_embedding_response_get_size", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingResponseGetValuesFunc = &lazyFun{name: "litert_lm_embedding_response_get_values", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingResponsesDeleteFunc   = &lazyFun{name: "litert_lm_embedding_responses_delete", ret: &ffi.TypeVoid, args: argsPtr}
	embeddingResponsesGetSizeFunc  = &lazyFun{name: "litert_lm_embedding_responses_get_size", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingResponsesGetAtFunc    = &lazyFun{name: "litert_lm_embedding_responses_get_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}

	// ---- Embedding Engine ----
	embeddingEngineCreateFunc                = &lazyFun{name: "litert_lm_embedding_engine_create", ret: &ffi.TypeSint32, args: argsPtrPtr}
	embeddingEngineDeleteFunc                = &lazyFun{name: "litert_lm_embedding_engine_delete", ret: &ffi.TypeVoid, args: argsPtr}
	embeddingEngineComputeEmbeddingFunc      = &lazyFun{name: "litert_lm_embedding_engine_compute_embedding", ret: &ffi.TypeSint32, args: argsPtrPtrSizeTPtrPtr}
	embeddingEngineComputeEmbeddingBatchFunc = &lazyFun{name: "litert_lm_embedding_engine_compute_embedding_batch", ret: &ffi.TypeSint32, args: argsPtrPtrPtrSizeTPtrPtr}

	// ---- Differential Model Sync (c/model_sync.h, C API 1.1.0+) ----
	modelSyncRangeWriterWriteFunc                = &lazyFun{name: "litert_lm_model_sync_range_writer_write", ret: &ffi.TypeSint32, args: argsPtrPtrSizeT}
	modelSyncRangeWriterSetErrorFunc             = &lazyFun{name: "litert_lm_model_sync_range_writer_set_error", ret: &ffi.TypeSint32, args: argsPtrPtr}
	modelSyncOptionsCreateFunc                   = &lazyFun{name: "litert_lm_model_sync_options_create", ret: &ffi.TypeSint32, args: argsPtr}
	modelSyncOptionsDeleteFunc                   = &lazyFun{name: "litert_lm_model_sync_options_delete", ret: &ffi.TypeVoid, args: argsPtr}
	modelSyncOptionsSetFullDownloadThresholdFunc = &lazyFun{name: "litert_lm_model_sync_options_set_full_download_threshold", ret: &ffi.TypeSint32, args: argsPtrDouble}
	modelSyncPlanCreateFromFileFunc              = &lazyFun{name: "litert_lm_model_sync_plan_create_from_file", ret: &ffi.TypeSint32, args: argsPtrPtrPtrPtrPtr}
	modelSyncPlanDeleteFunc                      = &lazyFun{name: "litert_lm_model_sync_plan_delete", ret: &ffi.TypeVoid, args: argsPtr}
	modelSyncPlanIsUpToDateFunc                  = &lazyFun{name: "litert_lm_model_sync_plan_is_up_to_date", ret: &ffi.TypeSint32, args: argsPtrPtr}
	modelSyncPlanGetBytesToDownloadFunc          = &lazyFun{name: "litert_lm_model_sync_plan_get_bytes_to_download", ret: &ffi.TypeSint32, args: argsPtrPtr}
	modelSyncPlanGetBytesToReuseFunc             = &lazyFun{name: "litert_lm_model_sync_plan_get_bytes_to_reuse", ret: &ffi.TypeSint32, args: argsPtrPtr}
	modelSyncPlanGetTotalRemoteSizeFunc          = &lazyFun{name: "litert_lm_model_sync_plan_get_total_remote_size", ret: &ffi.TypeSint32, args: argsPtrPtr}
	modelSyncPlanFormatFunc                      = &lazyFun{name: "litert_lm_model_sync_plan_format", ret: &ffi.TypeSint32, args: argsPtrPtr}
	modelSyncUpdateFunc                          = &lazyFun{name: "litert_lm_model_sync_update", ret: &ffi.TypeSint32, args: argsPtrPtrPtrPtrPtr}
	modelSyncCacheSyncFunc                       = &lazyFun{name: "litert_lm_model_sync_cache_sync", ret: &ffi.TypeSint32, args: argsPtrPtrPtrPtrPtrPtr}
	modelSyncResultDeleteFunc                    = &lazyFun{name: "litert_lm_model_sync_result_delete", ret: &ffi.TypeVoid, args: argsPtr}
	modelSyncResultGetCachedPathFunc             = &lazyFun{name: "litert_lm_model_sync_result_get_cached_path", ret: &ffi.TypeSint32, args: argsPtrPtr}

	// ---- Experimental Hooks (c/experimental.h) ----
	experimentalEngineUpdateGpuEnableMetalResidencySetFunc   = &lazyFun{name: "litert_lm_experimental_engine_update_gpu_enable_metal_residency_set", ret: &ffi.TypeSint32, args: argsPtrUint8}
	experimentalEngineSettingsSetEnableDebuggerFunc          = &lazyFun{name: "litert_lm_experimental_engine_settings_set_enable_debugger", ret: &ffi.TypeSint32, args: argsPtrUint8}
	experimentalEngineSettingsSetGPUUseIRModelFunc           = &lazyFun{name: "litert_lm_experimental_engine_settings_set_gpu_use_ir_model", ret: &ffi.TypeSint32, args: argsPtrUint8}
	experimentalEngineSettingsSetHeadChunkedAttentionMiBFunc = &lazyFun{name: "litert_lm_experimental_engine_settings_set_head_chunked_attention_mib", ret: &ffi.TypeSint32, args: argsPtrSint32}
	experimentalEngineSettingsSetKVCacheTypeFunc             = &lazyFun{name: "litert_lm_experimental_engine_settings_set_kv_cache_type", ret: &ffi.TypeSint32, args: argsPtrSint32}
	experimentalSessionGetDebugInfoFunc                      = &lazyFun{name: "litert_lm_experimental_session_get_debug_info", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalConversationGetSessionDebugInfoFunc          = &lazyFun{name: "litert_lm_experimental_conversation_get_session_debug_info", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalSessionDebugInfoDeleteFunc                   = &lazyFun{name: "litert_lm_experimental_session_debug_info_delete", ret: &ffi.TypeVoid, args: argsPtr}
	experimentalSessionDebugInfoGetCaptureDirFunc            = &lazyFun{name: "litert_lm_experimental_session_debug_info_get_capture_dir", ret: &ffi.TypeSint32, args: argsPtrPtr}

	// ---- Experimental Decision Engine (c/decision_engine.h, C API 1.2.0+) ----
	experimentalDecisionEngineCreateFunc                  = &lazyFun{name: "litert_lm_experimental_decision_engine_create", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionEngineCreateFromEngineFunc        = &lazyFun{name: "litert_lm_experimental_decision_engine_create_from_engine", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionEngineDeleteFunc                  = &lazyFun{name: "litert_lm_experimental_decision_engine_delete", ret: &ffi.TypeVoid, args: argsPtr}
	experimentalDecisionEngineDecideFunc                  = &lazyFun{name: "litert_lm_experimental_decision_engine_decide", ret: &ffi.TypeSint32, args: argsPtrPtrSizeTPtrPtr}
	experimentalDecisionQuestionCreateNoulFunc            = &lazyFun{name: "litert_lm_experimental_decision_question_create_noul", ret: &ffi.TypeSint32, args: argsPtrPtrPtr}
	experimentalDecisionQuestionCreateChoiceFunc          = &lazyFun{name: "litert_lm_experimental_decision_question_create_choice", ret: &ffi.TypeSint32, args: argsPtrPtrPtr}
	experimentalDecisionQuestionCreateScoreFunc           = &lazyFun{name: "litert_lm_experimental_decision_question_create_score", ret: &ffi.TypeSint32, args: argsPtrPtrPtr}
	experimentalDecisionQuestionDeleteFunc                = &lazyFun{name: "litert_lm_experimental_decision_question_delete", ret: &ffi.TypeVoid, args: argsPtr}
	experimentalDecisionQuestionSetTrueDescriptionFunc    = &lazyFun{name: "litert_lm_experimental_decision_question_set_true_description", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionQuestionSetFalseDescriptionFunc   = &lazyFun{name: "litert_lm_experimental_decision_question_set_false_description", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionQuestionAddOptionFunc             = &lazyFun{name: "litert_lm_experimental_decision_question_add_option", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionQuestionAddLevelFunc              = &lazyFun{name: "litert_lm_experimental_decision_question_add_level", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionOptionCreateFunc                  = &lazyFun{name: "litert_lm_experimental_decision_option_create", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionOptionDeleteFunc                  = &lazyFun{name: "litert_lm_experimental_decision_option_delete", ret: &ffi.TypeVoid, args: argsPtr}
	experimentalDecisionOptionSetDescriptionFunc          = &lazyFun{name: "litert_lm_experimental_decision_option_set_description", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionRequestCreateFunc                 = &lazyFun{name: "litert_lm_experimental_decision_request_create", ret: &ffi.TypeSint32, args: argsPtr}
	experimentalDecisionRequestDeleteFunc                 = &lazyFun{name: "litert_lm_experimental_decision_request_delete", ret: &ffi.TypeVoid, args: argsPtr}
	experimentalDecisionRequestSetTemperatureFunc         = &lazyFun{name: "litert_lm_experimental_decision_request_set_temperature", ret: &ffi.TypeSint32, args: argsPtrFloat}
	experimentalDecisionRequestAddQuestionFunc            = &lazyFun{name: "litert_lm_experimental_decision_request_add_question", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionResponseDeleteFunc                = &lazyFun{name: "litert_lm_experimental_decision_response_delete", ret: &ffi.TypeVoid, args: argsPtr}
	experimentalDecisionResponseGetNumAnswersFunc         = &lazyFun{name: "litert_lm_experimental_decision_response_get_num_answers", ret: &ffi.TypeSint32, args: argsPtrPtr}
	experimentalDecisionResponseGetAnswerIDAtFunc         = &lazyFun{name: "litert_lm_experimental_decision_response_get_answer_id_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetAnswerTypeAtFunc       = &lazyFun{name: "litert_lm_experimental_decision_response_get_answer_type_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetConfidenceAtFunc       = &lazyFun{name: "litert_lm_experimental_decision_response_get_confidence_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetNoulAtFunc             = &lazyFun{name: "litert_lm_experimental_decision_response_get_noul_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetNoulValueAtFunc        = &lazyFun{name: "litert_lm_experimental_decision_response_get_noul_value_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetChoiceAtFunc           = &lazyFun{name: "litert_lm_experimental_decision_response_get_choice_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetScoreAtFunc            = &lazyFun{name: "litert_lm_experimental_decision_response_get_score_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetMostLikelyLevelAtFunc  = &lazyFun{name: "litert_lm_experimental_decision_response_get_most_likely_level_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetNumProbabilitiesAtFunc = &lazyFun{name: "litert_lm_experimental_decision_response_get_num_probabilities_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetProbabilitiesAtFunc    = &lazyFun{name: "litert_lm_experimental_decision_response_get_probabilities_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
	experimentalDecisionResponseGetOptionIDsAtFunc        = &lazyFun{name: "litert_lm_experimental_decision_response_get_option_ids_at", ret: &ffi.TypeSint32, args: argsPtrSizeTPtr}
)

// loadFuncs stashes the opened library so lazyFun can resolve symbols
// against it on first call. Symbol lookup itself happens lazily —
// missing symbols return StatusUnimplemented errors when their wrapper is
// actually invoked.
func loadFuncs(lib ffi.Lib) {
	rt.setMainLib(lib, true)
}
