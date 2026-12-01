package handler

// noticeText is the client-facing text of each Notice, taken from the legacy
// string table (Release/TMsrv/run/Language.txt; key and id in the comments) in
// its Windows-1252 bytes, as the 7662 client renders them. The legacy server
// never sent a numeric notice code: every _NN_*/_DN_* notification is a
// SendClientMessage (MSG_MessagePanel) carrying g_pMessageStringTable[id]
// (e.g. TMSrv ProcessDBMessage.cpp:603 for _NN_Wrong_Password).
//
// Parameterised entries are fixed to the argument the legacy path uses:
// NoticeBlocked is _SN_Blocked_Account with grade "X" (block Parm 0,
// ProcessDBMessage.cpp:539-540). The obsolete duel and /reino codes have no
// text because nothing sends them. Some notices share a text on purpose
// (NoticeCargoFull/NoticeCantGetMore2G, NoticeNotEnoughCoin/NoticeNotEnoughMoney):
// the legacy shows the same string for both situations.
var noticeText = map[Notice]string{
	NoticeVersionMismatch:     "Vers\xe3o do jogo incompat\xedvel com os servidores. Atualize o jogo pelo launcher.", // _NN_Version_Not_Match_Rerun (36)
	NoticeLoginNow:            "Realizando login. Aguarde...",                                                        // _NN_WAITFORLOGIN (470)
	Notice3WrongPass:          "3 tentativas de senha incorreta ocasiona bloqueio de acesso durante 5 min.",          // _NN_3_Tims_Wrong_Pass (37)
	NoticeBadPass:             "Senha incorreta.",                                                                    // _NN_Wrong_Password (133)
	NoticeNoAccount:           "Conta inexistente.",                                                                  // _NN_No_Account_With_That_Name (131)
	NoticeBlocked:             "Conta bloqueada Grade X, entre em contato com Suporte.",                              // _SN_Blocked_Account (132)
	NoticeSelectCharacter:     "Por favor selecione um personagem.",                                                  // _NN_SelectCharacter (34)
	NoticeDeletingWait:        "Excluindo personagem. Aguarde...",                                                    // _NN_WAITFORDELCHAR (469)
	NoticeDBError:             "Tente conectar novamente.",                                                           // _NN_Try_Reconnect (130)
	NoticeCantDropHere:        "N\xe3o h\xe1 mais espa\xe7o.",                                                        // _NN_Cant_Drop_Here (72)
	NoticeCantAutoTrade:       "N\xe3o \xe9 possi\xedvel durante a auto venda.",                                      // _NN_CantWhenAutoTrade (170)
	NoticeNotConnected:        "O jogador n\xe3o est\xe1 conectado.",                                                 // _NN_Not_Connected (91)
	NoticeDenyWhisper:         "N\xe3o \xe9 poss\xedvel sussurrar para este jogador.",                                // _NN_Deny_Whisper (165)
	NoticeBillingDenied:       "Voc\xea usou todo o tempo de servi\xe7o.",                                            // _NN_Billing_Notice3 (126)
	NoticeCargoFull:           "N\xe3o \xe9 poss\xedvel armazenar mais que 2 bilh\xf5es de Gold.",                    // _NN_Cant_get_more_than_2G (273)
	NoticeReqNotMet:           "N\xedvel Insuficiente. Isto n\xe3o pode ser utilizado.",                              // _NN_Level_limit (298)
	NoticeCantEatMore:         "N\xe3o \xe9 poss\xedvel comer mais.",                                                 // _NN_CantEatMore (345)
	NoticeOtherClassSkill:     "N\xe3o pode aprender habilidades de outra classe.",                                   // _NN_Cant_Learn_Other_Class_Skill (107)
	NoticeNotEnoughSkillPoint: "N\xe3o possui pontos suficientes.",                                                   // _NN_Not_Enough_Skill_Point (108)
	NoticeOnlyOneEighthSkill:  "8\xaa Skill pode ser somente da 1\xaa Classe.",                                       // _NN_Only_OneSkillLearn (402)
	NoticeLearnPrereq:         "\xc9 necess\xe1rio aprendar todas as skills antes da 8\xaa Skill.",                   // _NN_Befor_LearnSkill (403)
	NoticeAlreadyLearned:      "Voc\xea j\xe1 aprendeu essa habilidade.",                                             // _NN_Already_Learned_It (109)
	NoticeNotEnoughCoin:       "N\xe3o possui gold suficiente.",                                                      // _NN_Not_Enough_Money (113)
	NoticeMaxPoint:            "N\xe3o pode colocar mais pontos.",                                                    // _NN_Maximum_Point_Now (105)
	NoticeOnlyToEquips:        "Poss\xedvel somente com armas e armaduras equipadas.",                                // _NN_Only_To_Equips (74)
	NoticeCantRefineMore:      "Este item n\xe3o pode ser mais refinado.",                                            // _NN_Cant_Refine_More (75)
	NoticeFailToRefine:        "Refina\xe7\xe3o falhou.",                                                             // _NN_Fail_To_Refine (76)
	NoticeRefineSuccess:       "Obteve sucesso na refina\xe7\xe3o.",                                                  // _NN_Refine_Success (176)
	NoticeIncubated:           "Incuba\xe7\xe3o sucedida.",                                                           // _NN_INCUBATED (253)
	NoticeIncuWaitMore:        "Incuba\xe7\xe3o n\xe3o est\xe1 pronta.",                                              // _NN_Incu_Wait_More (261)
	NoticeMountLevel:          "Sua montaria cresceu.",                                                               // _NN_Mount_Level (263)
	NoticeIncuProceed:         "Per\xedodo de incuba\xe7\xe3o foi reduzido.",                                         // _NN_Incu_Proceed (262)
	NoticeNoEmptySlot:         "N\xe3o h\xe1 espa\xe7o para o Arch. Exclua um personagem.",                           // _NN_NoEmptySlot (307)
	NoticeMaxBag:              "Voc\xea j\xe1 possui as 2 bolsas ativadas.",                                          // _NN_MAX_BAG (531)
	NoticeNoKey:               "Voc\xea n\xe3o possui uma chave.",                                                    // _NN_No_Key (79)
	NoticeCantUseHere:         "N\xe3o est\xe1 dispon\xedvel nesta \xe1rea.",                                         // _NN_Cant_Use_That_Here (96)
	NoticeSetWarp:             "Localiza\xe7\xe3o foi armazenada.",                                                   // _NN_Set_Warp (186)
	NoticeOnlyVillage:         "Apenas na cidade.",                                                                   // _NN_OnlyVillage (172)
	NoticeNotEnoughMoney:      "N\xe3o possui gold suficiente.",                                                      // _NN_Not_Enough_Money (113)
	NoticeCantGetMore2G:       "N\xe3o \xe9 poss\xedvel armazenar mais que 2 bilh\xf5es de Gold.",                    // _NN_Cant_get_more_than_2G (273)
	NoticeNoSpaceToTrade:      "N\xe3o h\xe1 espa\xe7o no invent\xe1rio para realizar transa\xe7\xf5es.",             // _NN_You_Have_No_Space_To_Trade (86)
	NoticeItemSold:            "O item foi vendido.",                                                                 // _NN_ItemSold (171)
	NoticeAlreadyDone:         "Voc\xea j\xe1 completou esta Quest.",                                                 // _NN_Youve_Done_It_Already (71)
}
